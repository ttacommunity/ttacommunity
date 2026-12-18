// Pure-Go pill detection, icon cropping, and sprite signature matching for TTA Online Game Results screenshots.
package cardvision

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"slices"
	"sort"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/ttacards"
)

const (
	leaderMatchThreshold = 0.65
	wonderMatchThreshold = 0.72
	sigGridSize          = 16
	thumbSize            = 44
)

// DetectedIcon is one cropped leader portrait or wonder miniature from a screenshot.
type DetectedIcon struct {
	Seat       int
	Kind       ttacards.Kind
	Index      int
	CardID     string
	Confidence float64
	Source     string // "sprite", "ai", or "unknown"
	Thumbnail  string // data:image/png;base64,...
	Signature  []float32
}

// ParseResult holds the parsed seats, per-icon crops/matches, and current sprite library progress.
type ParseResult struct {
	Seats          []store.SeatCardsInput
	DetectedIcons  []DetectedIcon
	LearnedLeaders int
	LearnedWonders int
	UsedAI         bool
}

type rect struct {
	x0, y0, x1, y1 int
}

// CountLearnedSprites returns the number of distinct leader and wonder card IDs in sprites.
func CountLearnedSprites(sprites []store.CardSprite) (leaders, wonders int) {
	seenL := map[string]bool{}
	seenW := map[string]bool{}
	for _, s := range sprites {
		if s.Kind == ttacards.KindLeader {
			seenL[s.CardID] = true
		} else if s.Kind == ttacards.KindWonder {
			seenW[s.CardID] = true
		}
	}
	return len(seenL), len(seenW)
}

// ExtractIcons locates the player result pills in a TTA Online Game Results screenshot and crops each leader and wonder icon.
func ExtractIcons(imageBytes []byte, seats []SeatPlayer) ([]DetectedIcon, bool) {
	if len(seats) < 2 || len(seats) > 4 {
		return nil, false
	}
	img, _, err := image.Decode(bytes.NewReader(imageBytes))
	if err != nil {
		return nil, false
	}
	pills := detectPills(img, len(seats))
	if len(pills) != len(seats) {
		return nil, false
	}
	// Online Game Results stacks players top-to-bottom by finishing placement (then culture descending).
	ordered := slices.Clone(seats)
	slices.SortFunc(ordered, func(a, b SeatPlayer) int {
		if a.Placement != b.Placement {
			return a.Placement - b.Placement
		}
		if a.Culture != b.Culture {
			if a.Culture > b.Culture {
				return -1
			}
			return 1
		}
		return a.Seat - b.Seat
	})

	var icons []DetectedIcon
	for i, pill := range pills {
		seatNum := ordered[i].Seat
		leaders, wonders, strip := extractPillIcons(img, pill)
		for idx, lr := range leaders {
			icons = append(icons, DetectedIcon{
				Seat:      seatNum,
				Kind:      ttacards.KindLeader,
				Index:     idx,
				Source:    "unknown",
				Thumbnail: encodeThumbnail(img, lr),
				Signature: leaderSignature(img, lr),
			})
		}
		for idx, wr := range wonders {
			icons = append(icons, DetectedIcon{
				Seat:      seatNum,
				Kind:      ttacards.KindWonder,
				Index:     idx,
				Source:    "unknown",
				Thumbnail: encodeThumbnail(img, wr),
				Signature: wonderSignature(img, wr, strip),
			})
		}
	}
	return icons, len(icons) > 0
}

// MatchSprites matches each detected icon against confirmed sprites and reports whether every icon matched.
func MatchSprites(icons []DetectedIcon, sprites []store.CardSprite) bool {
	if len(icons) == 0 || len(sprites) == 0 {
		return false
	}
	allMatched := true
	for i := range icons {
		threshold := wonderMatchThreshold
		if icons[i].Kind == ttacards.KindLeader {
			threshold = leaderMatchThreshold
		}
		bestCard := ""
		bestSim := -1.0
		for _, sp := range sprites {
			if sp.Kind != icons[i].Kind || len(sp.Signature) != len(icons[i].Signature) {
				continue
			}
			sim := cosineSim(icons[i].Signature, sp.Signature)
			if sim > bestSim {
				bestSim = sim
				bestCard = sp.CardID
			}
		}
		if bestCard != "" && bestSim >= threshold {
			icons[i].CardID = bestCard
			icons[i].Confidence = bestSim
			icons[i].Source = "sprite"
		} else {
			allMatched = false
		}
	}
	return allMatched
}

func rgbAt(img image.Image, x, y int) (uint8, uint8, uint8) {
	r, g, b, _ := img.At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

func isBrightPillPixel(r, g, b uint8) bool {
	return 0.299*float64(r)+0.587*float64(g)+0.114*float64(b) >= 105
}

func detectPills(img image.Image, expectedSeats int) []rect {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 100 || h < 80 {
		return nil
	}
	rowMaxSpan := make([]rect, h)
	maxGap := max(12, w/22)
	for y := 0; y < h; y++ {
		bestLen, bestX0, bestX1 := 0, 0, 0
		curX0, gap := -1, 0
		for x := 0; x < w; x++ {
			r, g, bl := rgbAt(img, b.Min.X+x, b.Min.Y+y)
			if isBrightPillPixel(r, g, bl) {
				if curX0 < 0 {
					curX0 = x
				}
				gap = 0
			} else if curX0 >= 0 {
				gap++
				if gap > maxGap {
					x1 := x - gap
					if x1-curX0 > bestLen {
						bestLen, bestX0, bestX1 = x1-curX0, curX0, x1
					}
					curX0, gap = -1, 0
				}
			}
		}
		if curX0 >= 0 {
			x1 := w - gap
			if x1-curX0 > bestLen {
				bestLen, bestX0, bestX1 = x1-curX0, curX0, x1
			}
		}
		if bestLen > w/5 {
			rowMaxSpan[y] = rect{bestX0, y, bestX1, y + 1}
		}
	}
	// Bridge 1-row vertical gaps caused by dark score digits or leader hats.
	for y := 1; y < h-1; y++ {
		if rowMaxSpan[y].x1 == 0 && rowMaxSpan[y-1].x1 > 0 && rowMaxSpan[y+1].x1 > 0 {
			rowMaxSpan[y] = rowMaxSpan[y-1]
		}
	}

	type band struct{ y0, y1, x0, x1 int }
	var bands []band
	inBand := false
	var cur band
	var x0s, x1s []int
	flush := func() {
		if !inBand {
			return
		}
		sort.Ints(x0s)
		sort.Ints(x1s)
		cur.x0 = x0s[len(x0s)*15/100]
		cur.x1 = x1s[len(x1s)*85/100]
		bh := cur.y1 - cur.y0
		bw := cur.x1 - cur.x0
		aspect := float64(bw) / float64(max(1, bh))
		if bh >= h/25 && bh <= h/3 && aspect >= 2.5 && aspect <= 7.5 {
			bands = append(bands, cur)
		}
		inBand = false
		x0s, x1s = x0s[:0], x1s[:0]
	}
	for y := 0; y < h; y++ {
		sp := rowMaxSpan[y]
		if sp.x1 > sp.x0 {
			if !inBand {
				inBand = true
				cur = band{y0: y, y1: y + 1}
			} else {
				cur.y1 = y + 1
			}
			x0s = append(x0s, sp.x0)
			x1s = append(x1s, sp.x1)
		} else {
			flush()
		}
	}
	flush()
	if len(bands) < expectedSeats {
		return nil
	}

	bestScore := math.MaxFloat64
	var best []band
	var choose func(start int, picked []band)
	choose = func(start int, picked []band) {
		if len(picked) == expectedSeats {
			meanH, meanX1 := 0.0, 0.0
			for _, p := range picked {
				meanH += float64(p.y1 - p.y0)
				meanX1 += float64(p.x1)
			}
			meanH /= float64(len(picked))
			meanX1 /= float64(len(picked))
			score := 0.0
			for _, p := range picked {
				score += math.Abs(float64(p.y1-p.y0)-meanH)/meanH*10 + math.Abs(float64(p.x1)-meanX1)/meanH*5
			}
			for i := 1; i < len(picked); i++ {
				gap := float64(picked[i].y0 - picked[i-1].y1)
				if gap < 0 || gap > meanH*0.8 {
					score += 50
				}
			}
			if score < bestScore {
				bestScore = score
				best = append([]band(nil), picked...)
			}
			return
		}
		for i := start; i < len(bands); i++ {
			choose(i+1, append(picked, bands[i]))
		}
	}
	choose(0, nil)
	if bestScore > 25 {
		return nil
	}
	out := make([]rect, len(best))
	for i, bd := range best {
		out[i] = rect{bd.x0, bd.y0, bd.x1, bd.y1}
	}
	return out
}

func extractPillIcons(img image.Image, pill rect) (leaders []rect, wonders []rect, strip rect) {
	b := img.Bounds()
	ph := float64(pill.y1 - pill.y0)
	stripRight := int(math.Round(float64(pill.x1) - 1.32*ph))
	stripLeft := int(math.Round(float64(pill.x1) - 3.35*ph))
	if stripLeft < pill.x0 {
		stripLeft = pill.x0
	}
	stripTop := int(math.Round(float64(pill.y0) + 0.30*ph))
	stripBot := int(math.Round(float64(pill.y1) - 0.18*ph))
	strip = rect{stripLeft, stripTop, stripRight, stripBot}

	cy := float64(pill.y0+pill.y1) / 2.0
	innerR := 0.29 * ph
	step := 0.48 * ph
	firstCX := float64(pill.x1) - 3.96*ph
	var lrs []rect
	for k := 0; k < 4; k++ {
		cx := firstCX - float64(k)*step
		if cx-innerR < float64(pill.x0)+0.08*ph {
			break
		}
		lrs = append(lrs, rect{
			x0: max(0, int(math.Round(cx-innerR))),
			y0: max(0, int(math.Round(cy-innerR))),
			x1: min(b.Dx(), int(math.Round(cx+innerR))),
			y1: min(b.Dy(), int(math.Round(cy+innerR))),
		})
	}
	slices.Reverse(lrs)
	leaders = lrs

	sw, sh := strip.x1-strip.x0, strip.y1-strip.y0
	if sw <= 4 || sh <= 4 {
		return leaders, nil, strip
	}
	rowMedR, rowMedG, rowMedB := stripRowMedians(img, strip)
	colCount := make([]int, sw)
	colMinY := make([]int, sw)
	colMaxY := make([]int, sw)
	for x := 0; x < sw; x++ {
		colMinY[x] = sh
		colMaxY[x] = -1
		for y := 0; y < sh; y++ {
			r, g, bl := rgbAt(img, b.Min.X+strip.x0+x, b.Min.Y+strip.y0+y)
			dr, dg, db := int(r)-rowMedR[y], int(g)-rowMedG[y], int(bl)-rowMedB[y]
			if math.Sqrt(float64(dr*dr+dg*dg+db*db)) > 38 {
				colCount[x]++
				if y < colMinY[x] {
					colMinY[x] = y
				}
				if y > colMaxY[x] {
					colMaxY[x] = y
				}
			}
		}
	}

	inBlob, bx0, gap := false, 0, 0
	maxGap := max(1, int(math.Round(0.02*ph)))
	minBlobW := max(4, int(math.Round(0.10*ph)))
	minColH := max(3, sh/9)
	emit := func(bx1 int) {
		if bx1-bx0 < minBlobW {
			return
		}
		miny, maxy := sh, 0
		for cx := bx0; cx < bx1; cx++ {
			if colMinY[cx] < miny {
				miny = colMinY[cx]
			}
			if colMaxY[cx] > maxy {
				maxy = colMaxY[cx]
			}
		}
		if maxy >= miny {
			wonders = append(wonders, rect{strip.x0 + bx0, strip.y0 + miny, strip.x0 + bx1, strip.y0 + maxy + 1})
		}
	}
	for x := 0; x < sw; x++ {
		if colCount[x] >= minColH {
			if !inBlob {
				inBlob, bx0 = true, x
			}
			gap = 0
		} else if inBlob {
			gap++
			if gap > maxGap {
				emit(x - gap)
				inBlob, gap = false, 0
			}
		}
	}
	if inBlob {
		emit(sw - gap)
	}
	return leaders, wonders, strip
}

func stripRowMedians(img image.Image, strip rect) (medR, medG, medB []int) {
	b := img.Bounds()
	sw, sh := strip.x1-strip.x0, strip.y1-strip.y0
	medR, medG, medB = make([]int, sh), make([]int, sh), make([]int, sh)
	rs, gs, bs := make([]int, sw), make([]int, sw), make([]int, sw)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			r, g, bl := rgbAt(img, b.Min.X+strip.x0+x, b.Min.Y+strip.y0+y)
			rs[x], gs[x], bs[x] = int(r), int(g), int(bl)
		}
		sort.Ints(rs)
		sort.Ints(gs)
		sort.Ints(bs)
		medR[y], medG[y], medB[y] = rs[sw/2], gs[sw/2], bs[sw/2]
	}
	return medR, medG, medB
}

func leaderSignature(img image.Image, r rect) []float32 {
	b := img.Bounds()
	w, h := float64(max(1, r.x1-r.x0)), float64(max(1, r.y1-r.y0))
	vec := make([]float64, 0, sigGridSize*sigGridSize*3)
	for gy := 0; gy < sigGridSize; gy++ {
		dy := (float64(gy)+0.5)/sigGridSize - 0.5
		for gx := 0; gx < sigGridSize; gx++ {
			dx := (float64(gx)+0.5)/sigGridSize - 0.5
			if dx*dx+dy*dy > 0.22 {
				continue
			}
			x := r.x0 + int(math.Floor((float64(gx)+0.5)*w/sigGridSize))
			y := r.y0 + int(math.Floor((float64(gy)+0.5)*h/sigGridSize))
			cr, cg, cb := rgbAt(img, b.Min.X+x, b.Min.Y+y)
			vec = append(vec, float64(cr), float64(cg), float64(cb))
		}
	}
	return normalizeVector(vec)
}

func wonderSignature(img image.Image, r, strip rect) []float32 {
	b := img.Bounds()
	w, h := float64(max(1, r.x1-r.x0)), float64(max(1, r.y1-r.y0))
	medR, medG, medB := stripRowMedians(img, strip)
	vec := make([]float64, 0, sigGridSize*sigGridSize*3)
	for gy := 0; gy < sigGridSize; gy++ {
		y := r.y0 + int(math.Floor((float64(gy)+0.5)*h/sigGridSize))
		sy := max(0, min(len(medR)-1, y-strip.y0))
		for gx := 0; gx < sigGridSize; gx++ {
			x := r.x0 + int(math.Floor((float64(gx)+0.5)*w/sigGridSize))
			cr, cg, cb := rgbAt(img, b.Min.X+x, b.Min.Y+y)
			dr, dg, db := int(cr)-medR[sy], int(cg)-medG[sy], int(cb)-medB[sy]
			if math.Sqrt(float64(dr*dr+dg*dg+db*db)) <= 32 {
				// Mask out player-colored strip background so wonders match across player colors.
				vec = append(vec, 0, 0, 0)
			} else {
				vec = append(vec, float64(cr), float64(cg), float64(cb))
			}
		}
	}
	return normalizeVector(vec)
}

func normalizeVector(vec []float64) []float32 {
	if len(vec) == 0 {
		return nil
	}
	mean := 0.0
	for _, v := range vec {
		mean += v
	}
	mean /= float64(len(vec))
	norm := 0.0
	for i := range vec {
		vec[i] -= mean
		norm += vec[i] * vec[i]
	}
	norm = math.Sqrt(norm)
	out := make([]float32, len(vec))
	if norm == 0 {
		return out
	}
	for i, v := range vec {
		out[i] = float32(v / norm)
	}
	return out
}

func cosineSim(a, b []float32) float64 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

func encodeThumbnail(img image.Image, r rect) string {
	b := img.Bounds()
	w, h := max(1, r.x1-r.x0), max(1, r.y1-r.y0)
	dst := image.NewRGBA(image.Rect(0, 0, thumbSize, thumbSize))
	for ty := 0; ty < thumbSize; ty++ {
		sy := r.y0 + ty*h/thumbSize
		for tx := 0; tx < thumbSize; tx++ {
			sx := r.x0 + tx*w/thumbSize
			cr, cg, cb := rgbAt(img, b.Min.X+sx, b.Min.Y+sy)
			dst.SetRGBA(tx, ty, color.RGBA{cr, cg, cb, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
