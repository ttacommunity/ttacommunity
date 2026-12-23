// Pure-Go pill detection, icon cropping, and baked-in 80-card sprite matching for TTA Online Game Results screenshots.
package cardvision

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"slices"
	"sort"
	"sync"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/ttacards"
)

//go:embed baked_sprites.json
var bakedSpritesJSON []byte

type bakedSprite struct {
	CardID string    `json:"card_id"`
	Kind   string    `json:"kind"`
	Age    string    `json:"age"`
	W      int       `json:"w"`
	H      int       `json:"h"`
	RGB    []float32 `json:"rgb"`
}

var loadBakedSprites = sync.OnceValue(func() []bakedSprite {
	var out []bakedSprite
	if err := json.Unmarshal(bakedSpritesJSON, &out); err != nil {
		panic("cardvision: invalid embedded baked_sprites.json: " + err.Error())
	}
	return out
})

const (
	leaderGridSize       = 20
	wonderGridW          = 20
	wonderGridH          = 16
	leaderMatchThreshold = 0.50
	wonderMatchThreshold = 0.45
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

// CountLearnedSprites returns the number of distinct leader and wonder card IDs in the embedded library (plus any extra sprites).
func CountLearnedSprites(extra []store.CardSprite) (leaders, wonders int) {
	seenL := map[string]bool{}
	seenW := map[string]bool{}
	for _, s := range loadBakedSprites() {
		if s.Kind == string(ttacards.KindLeader) {
			seenL[s.CardID] = true
		} else if s.Kind == string(ttacards.KindWonder) {
			seenW[s.CardID] = true
		}
	}
	for _, s := range extra {
		if s.Kind == ttacards.KindLeader {
			seenL[s.CardID] = true
		} else if s.Kind == ttacards.KindWonder {
			seenW[s.CardID] = true
		}
	}
	return len(seenL), len(seenW)
}

// BakedSpriteView is one built-in reference template with a rendered PNG thumbnail for the admin viewer.
type BakedSpriteView struct {
	CardID    string
	Kind      ttacards.Kind
	Thumbnail string
}

// BakedSprites returns all embedded reference templates with rendered data-URI PNG thumbnails.
var BakedSprites = sync.OnceValue(func() []BakedSpriteView {
	raw := loadBakedSprites()
	out := make([]BakedSpriteView, len(raw))
	for i, sp := range raw {
		out[i] = BakedSpriteView{
			CardID:    sp.CardID,
			Kind:      ttacards.Kind(sp.Kind),
			Thumbnail: renderPatchThumbnail(sp.RGB, sp.W, sp.H),
		}
	}
	return out
})

func extraToBaked(extra []store.CardSprite) []bakedSprite {
	if len(extra) == 0 {
		return nil
	}
	out := make([]bakedSprite, 0, len(extra))
	for _, s := range extra {
		c, ok := ttacards.Lookup(s.CardID)
		if !ok {
			continue
		}
		if s.Kind == ttacards.KindLeader && len(s.Signature) == leaderGridSize*leaderGridSize*3 {
			out = append(out, bakedSprite{
				CardID: c.ID,
				Kind:   string(ttacards.KindLeader),
				Age:    string(c.Age),
				W:      leaderGridSize,
				H:      leaderGridSize,
				RGB:    s.Signature,
			})
		} else if s.Kind == ttacards.KindWonder && len(s.Signature) == wonderGridW*wonderGridH*3 {
			out = append(out, bakedSprite{
				CardID: c.ID,
				Kind:   string(ttacards.KindWonder),
				Age:    string(c.Age),
				W:      wonderGridW,
				H:      wonderGridH,
				RGB:    s.Signature,
			})
		}
	}
	return out
}

// MatchBakedScreenshot extracts all leader and wonder icons from an Online Game Results screenshot
// and matches them locally against the embedded 80-card sprite library plus any admin-learned DB sprites.
func MatchBakedScreenshot(imageBytes []byte, seats []SeatPlayer, extra []store.CardSprite) (ParseResult, bool) {
	if len(seats) < 2 || len(seats) > 4 {
		return ParseResult{}, false
	}
	img, _, err := image.Decode(bytes.NewReader(imageBytes))
	if err != nil {
		return ParseResult{}, false
	}
	pills := detectPills(img, len(seats))
	if len(pills) != len(seats) {
		return ParseResult{}, false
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

	baked := loadBakedSprites()
	if added := extraToBaked(extra); len(added) > 0 {
		baked = append(slices.Clone(baked), added...)
	}
	ageOrder := []string{"A", "I", "II", "III"}
	var icons []DetectedIcon
	for i, pill := range pills {
		seatNum := ordered[i].Seat
		leaders, wonders, strip := extractPillIcons(img, pill)
		for idx, lr := range leaders {
			rgb := leaderPatch(img, lr)
			filterAge := ""
			if len(leaders) == 4 && idx < 4 {
				filterAge = ageOrder[idx]
			}
			cardID, sim := bestBakedLeader(rgb, filterAge, baked)
			src := "unknown"
			if cardID != "" && sim >= leaderMatchThreshold {
				src = "sprite"
			} else {
				cardID = ""
			}
			icons = append(icons, DetectedIcon{
				Seat:       seatNum,
				Kind:       ttacards.KindLeader,
				Index:      idx,
				CardID:     cardID,
				Confidence: sim,
				Source:     src,
				Thumbnail:  encodeThumbnail(img, lr),
				Signature:  rgb,
			})
		}
		for idx, wr := range wonders {
			rgb := wonderPatch(img, wr, strip)
			cardID, sim := bestBakedWonder(rgb, baked)
			src := "unknown"
			if cardID != "" && sim >= wonderMatchThreshold {
				src = "sprite"
			} else {
				cardID = ""
			}
			icons = append(icons, DetectedIcon{
				Seat:       seatNum,
				Kind:       ttacards.KindWonder,
				Index:      idx,
				CardID:     cardID,
				Confidence: sim,
				Source:     src,
				Thumbnail:  encodeThumbnail(img, wr),
				Signature:  rgb,
			})
		}
	}
	learnedL, learnedW := CountLearnedSprites(extra)
	return ParseResult{
		Seats:          seatsFromIcons(icons, seats),
		DetectedIcons:  icons,
		LearnedLeaders: learnedL,
		LearnedWonders: learnedW,
		UsedAI:         false,
	}, true
}

func bestBakedLeader(rgb []float32, filterAge string, baked []bakedSprite) (string, float64) {
	bestCard := ""
	bestSim := -1.0
	for _, sp := range baked {
		if sp.Kind != string(ttacards.KindLeader) {
			continue
		}
		if filterAge != "" && sp.Age != filterAge {
			continue
		}
		if sim := leaderNCC(rgb, sp.RGB); sim > bestSim {
			bestSim, bestCard = sim, sp.CardID
		}
	}
	return bestCard, bestSim
}

func bestBakedWonder(rgb []float32, baked []bakedSprite) (string, float64) {
	bestCard := ""
	bestSim := -1.0
	for _, sp := range baked {
		if sp.Kind != string(ttacards.KindWonder) {
			continue
		}
		if sim := wonderNCC(rgb, sp.RGB); sim > bestSim {
			bestSim, bestCard = sim, sp.CardID
		}
	}
	return bestCard, bestSim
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
		if bh >= h/25 && bh <= h*48/100 && aspect >= 2.5 && aspect <= 7.5 {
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
	// Align all pills to the minimum x1 so the winner's golden glow rays never shift Pill 1's boxes.
	if len(best) > 1 {
		minX1 := best[0].x1
		for _, bd := range best[1:] {
			if bd.x1 < minX1 {
				minX1 = bd.x1
			}
		}
		for i := range best {
			best[i].x1 = minX1
		}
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
	stripTop := int(math.Round(float64(pill.y0) + 0.34*ph))
	stripBot := int(math.Round(float64(pill.y1) - 0.19*ph))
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
			if math.Sqrt(float64(dr*dr+dg*dg+db*db)) > 48 {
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
	maxGap := max(2, int(math.Round(0.035*ph)))
	minBlobW := max(4, int(math.Round(0.10*ph)))
	minColH := max(3, sh/6)
	maxSingleW := max(minBlobW*2+2, int(math.Round(0.70*ph)))
	var emit func(x0, x1 int)
	emit = func(x0, x1 int) {
		for x0 < x1 && colCount[x0] < minColH {
			x0++
		}
		for x1 > x0 && colCount[x1-1] < minColH {
			x1--
		}
		bw := x1 - x0
		if bw < minBlobW {
			return
		}
		// When packed wonders (4-5 on one strip) sit closer than maxGap, split wide blobs at their deepest background valley.
		if bw > maxSingleW || (bw > int(math.Round(1.45*float64(sh))) && bw >= minBlobW*2+2) {
			lo, hi := x0+minBlobW, x1-minBlobW
			bestX, bestC := -1, sh+1
			for x := lo; x <= hi; x++ {
				if colCount[x] < bestC {
					bestC, bestX = colCount[x], x
				}
			}
			// Split if the valley is empty/near-empty (or clearly below minColH for an oversized blob).
			if bestX >= 0 && (bestC <= 1 || (bw > maxSingleW && bestC < minColH)) {
				emit(x0, bestX)
				emit(bestX+1, x1)
				return
			}
		}
		miny, maxy := sh, 0
		for cx := x0; cx < x1; cx++ {
			if colMinY[cx] < miny {
				miny = colMinY[cx]
			}
			if colMaxY[cx] > maxy {
				maxy = colMaxY[cx]
			}
		}
		if maxy >= miny {
			wonders = append(wonders, rect{strip.x0 + x0, strip.y0 + miny, strip.x0 + x1, strip.y0 + maxy + 1})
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
				emit(bx0, x-gap)
				inBlob, gap = false, 0
			}
		}
	}
	if inBlob {
		emit(bx0, sw-gap)
	}
	return leaders, wonders, strip
}

func stripRowMedians(img image.Image, strip rect) (medR, medG, medB []int) {
	b := img.Bounds()
	sw, sh := strip.x1-strip.x0, strip.y1-strip.y0
	medR, medG, medB = make([]int, sh), make([]int, sh), make([]int, sh)
	margin := max(3, sw/16)
	for y := 0; y < sh; y++ {
		var rs, gs, bs []int
		for x := 2; x < 2+margin && x < sw; x++ {
			r, g, bl := rgbAt(img, b.Min.X+strip.x0+x, b.Min.Y+strip.y0+y)
			rs, gs, bs = append(rs, int(r)), append(gs, int(g)), append(bs, int(bl))
		}
		for x := sw - margin - 2; x < sw-2 && x >= 0; x++ {
			r, g, bl := rgbAt(img, b.Min.X+strip.x0+x, b.Min.Y+strip.y0+y)
			rs, gs, bs = append(rs, int(r)), append(gs, int(g)), append(bs, int(bl))
		}
		sort.Ints(rs)
		sort.Ints(gs)
		sort.Ints(bs)
		medR[y], medG[y], medB[y] = rs[len(rs)/2], gs[len(gs)/2], bs[len(bs)/2]
	}
	return medR, medG, medB
}

func leaderPatch(img image.Image, r rect) []float32 {
	b := img.Bounds()
	w, h := float64(max(1, r.x1-r.x0)), float64(max(1, r.y1-r.y0))
	out := make([]float32, leaderGridSize*leaderGridSize*3)
	for gy := 0; gy < leaderGridSize; gy++ {
		y := r.y0 + int(math.Floor((float64(gy)+0.5)*h/leaderGridSize))
		for gx := 0; gx < leaderGridSize; gx++ {
			x := r.x0 + int(math.Floor((float64(gx)+0.5)*w/leaderGridSize))
			cr, cg, cb := rgbAt(img, b.Min.X+x, b.Min.Y+y)
			idx := (gy*leaderGridSize + gx) * 3
			out[idx], out[idx+1], out[idx+2] = float32(cr), float32(cg), float32(cb)
		}
	}
	return out
}

func wonderPatch(img image.Image, r, strip rect) []float32 {
	b := img.Bounds()
	sh := float64(max(1, strip.y1-strip.y0))
	scale := float64(wonderGridH) / sh
	cx := float64(r.x0+r.x1) / 2.0
	cy := float64(r.y0+r.y1) / 2.0
	medR, medG, medB := stripRowMedians(img, strip)
	out := make([]float32, wonderGridW*wonderGridH*3)
	for gy := 0; gy < wonderGridH; gy++ {
		sy := int(math.Round(cy + (float64(gy)-float64(wonderGridH)/2.0+0.5)/scale))
		rowIdx := max(0, min(len(medR)-1, sy-strip.y0))
		for gx := 0; gx < wonderGridW; gx++ {
			sx := int(math.Round(cx + (float64(gx)-float64(wonderGridW)/2.0+0.5)/scale))
			idx := (gy*wonderGridW + gx) * 3
			if sx < strip.x0 || sx >= strip.x1 || sy < strip.y0 || sy >= strip.y1 {
				out[idx], out[idx+1], out[idx+2] = -1, -1, -1
				continue
			}
			cr, cg, cb := rgbAt(img, b.Min.X+sx, b.Min.Y+sy)
			dr, dg, db := int(cr)-medR[rowIdx], int(cg)-medG[rowIdx], int(cb)-medB[rowIdx]
			if math.Sqrt(float64(dr*dr+dg*dg+db*db)) <= 36 {
				out[idx], out[idx+1], out[idx+2] = -1, -1, -1
			} else {
				out[idx], out[idx+1], out[idx+2] = float32(cr), float32(cg), float32(cb)
			}
		}
	}
	return out
}

func leaderNCC(a, b []float32) float64 {
	const G = leaderGridSize
	if len(a) != G*G*3 || len(b) != G*G*3 {
		return -1
	}
	best := -1.0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			var sumA, sumB, n float64
			for gy := 3; gy < G-3; gy++ {
				ny := gy + dy
				cy := (float64(gy)+0.5)/G - 0.5
				for gx := 3; gx < G-3; gx++ {
					cx := (float64(gx)+0.5)/G - 0.5
					if cx*cx+cy*cy > 0.14 {
						continue
					}
					nx := gx + dx
					ia := (gy*G + gx) * 3
					ib := (ny*G + nx) * 3
					sumA += float64(a[ia]) + float64(a[ia+1]) + float64(a[ia+2])
					sumB += float64(b[ib]) + float64(b[ib+1]) + float64(b[ib+2])
					n += 3
				}
			}
			meanA, meanB := sumA/n, sumB/n
			var dot, normA, normB float64
			for gy := 3; gy < G-3; gy++ {
				ny := gy + dy
				cy := (float64(gy)+0.5)/G - 0.5
				for gx := 3; gx < G-3; gx++ {
					cx := (float64(gx)+0.5)/G - 0.5
					if cx*cx+cy*cy > 0.14 {
						continue
					}
					nx := gx + dx
					ia := (gy*G + gx) * 3
					ib := (ny*G + nx) * 3
					for c := 0; c < 3; c++ {
						da := float64(a[ia+c]) - meanA
						db := float64(b[ib+c]) - meanB
						dot += da * db
						normA += da * da
						normB += db * db
					}
				}
			}
			if normA > 0 && normB > 0 {
				if sim := dot / math.Sqrt(normA*normB); sim > best {
					best = sim
				}
			}
		}
	}
	return best
}

func wonderNCC(a, b []float32) float64 {
	const G = wonderGridW
	const H = wonderGridH
	if len(a) != G*H*3 || len(b) != G*H*3 {
		return -1
	}
	best := -1.0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			var inter, union int
			var sumA, sumB, n float64
			for gy := 2; gy < H-2; gy++ {
				ny := gy + dy
				for gx := 2; gx < G-2; gx++ {
					nx := gx + dx
					ia := (gy*G + gx) * 3
					ib := (ny*G + nx) * 3
					fa := a[ia] >= 0
					fb := b[ib] >= 0
					if fa || fb {
						union++
					}
					if fa && fb {
						inter++
						sumA += float64(a[ia]) + float64(a[ia+1]) + float64(a[ia+2])
						sumB += float64(b[ib]) + float64(b[ib+1]) + float64(b[ib+2])
						n += 3
					}
				}
			}
			if union == 0 || inter < 8 {
				continue
			}
			iou := float64(inter) / float64(union)
			meanA, meanB := sumA/n, sumB/n
			var dot, normA, normB float64
			for gy := 2; gy < H-2; gy++ {
				ny := gy + dy
				for gx := 2; gx < G-2; gx++ {
					nx := gx + dx
					ia := (gy*G + gx) * 3
					ib := (ny*G + nx) * 3
					if a[ia] < 0 || b[ib] < 0 {
						continue
					}
					for c := 0; c < 3; c++ {
						da := float64(a[ia+c]) - meanA
						db := float64(b[ib+c]) - meanB
						dot += da * db
						normA += da * da
						normB += db * db
					}
				}
			}
			ncc := 0.0
			if normA > 0 && normB > 0 {
				ncc = max(0, dot/math.Sqrt(normA*normB))
			}
			if score := 0.55*iou + 0.45*ncc; score > best {
				best = score
			}
		}
	}
	return best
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

func renderPatchThumbnail(rgb []float32, w, h int) string {
	if w <= 0 || h <= 0 || len(rgb) < w*h*3 {
		return ""
	}
	scale := 2
	dst := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	clamp := func(v float32) uint8 {
		if v <= 0 {
			return 0
		}
		if v >= 255 {
			return 255
		}
		return uint8(math.Round(float64(v)))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := (y*w + x) * 3
			var c color.RGBA
			if rgb[idx] >= 0 {
				c = color.RGBA{clamp(rgb[idx]), clamp(rgb[idx+1]), clamp(rgb[idx+2]), 255}
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					dst.SetRGBA(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
