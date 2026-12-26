// Blitz tournaments: which series are blitz, each edition's format (Swiss rounds, then a knockout), points and
// entrants, read for admin with Discord names and for the site without them.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/blitz"
)

// BlitzFormat is how an edition runs: Swiss rounds, then a knockout of that many players (0 for none), and whether
// the semi-finals' losers play for third (a knockout of 4 or more only).
type BlitzFormat struct {
	SwissRounds, KnockoutSize int
	ThirdPlace                bool
}

// DefaultBlitzFormat is an edition's format until admin sets one: the US Open's.
var DefaultBlitzFormat = BlitzFormat{SwissRounds: 8, KnockoutSize: 8}

// BlitzPairing is how an edition's Swiss rounds are paired: round 1's method and order, and the later rounds'. An
// order (rating, lot or random) gives the Dutch system its starting ranks and breaks ties among equally close time
// zones.
type BlitzPairing struct {
	First, Later, FirstOrder, LaterOrder string
}

// DefaultBlitzPairing is a new edition's pairing: FIDE's Dutch system throughout, by rating.
var DefaultBlitzPairing = BlitzPairing{First: "dutch", Later: "dutch", FirstOrder: "rating", LaterOrder: "rating"}

// BlitzFirstMethods and BlitzLaterMethods are the methods round 1 and the later rounds may be paired by, and
// BlitzOrders the orders either may pair by.
var (
	BlitzFirstMethods = []string{"dutch", "dutch-timezone", "timezone", "random"}
	BlitzLaterMethods = []string{"dutch", "dutch-timezone", "timezone", "rating", "random"}
	BlitzOrders       = []string{"rating", "lot", "random"}
)

// ErrBadBlitzPairing means a method round 1 or the later rounds may not be paired by, or an order not offered.
var ErrBadBlitzPairing = errors.New("round 1 is paired by dutch, dutch-timezone, timezone or random, later rounds by those or rating, and each by rating, lot or random")

// ErrBlitzRanksFixed means an order cannot change to the other fixed one once round 1 has fixed the starting ranks.
var ErrBlitzRanksFixed = errors.New("the starting ranks are fixed")

// BlitzEditionRow is one edition of a blitz series as the lists show it: the series' slug and name, the
// edition's label and format, and how many entrants are in and dropped.
type BlitzEditionRow struct {
	Slug, Name, Edition string
	Format              BlitzFormat
	Entrants, Dropped   int
	// Flagged counts the players' reports flagged and waiting for an organiser.
	Flagged int
	// Points are what each outcome is worth, FIDE's until admin sets them.
	Points blitz.Scoring
	// Pairing is how its Swiss rounds are paired, DefaultBlitzPairing until admin sets it.
	Pairing BlitzPairing
	// RanksFixedBy is what fixed the starting ranks when round 1 was paired, "rating" or "lot"; "" before.
	RanksFixedBy string
	// Round is the latest published round's number, nil before the first is published; PairedRound is the latest
	// round's, published or not.
	Round, PairedRound *int
	// Champion is the winner of the published final, by username: nil until the final has a winner.
	Champion *string
	// Knockout is whether the knockout's first round is published; Bracket, whether the tournament is shown as one;
	// Shown, whether the site shows it at all (its rounds are published only then).
	Knockout, Bracket, Shown bool // SignUps is whether players may sign up, and until when.
	SignUps                  SignUps
	// Games is how its games are made on CGE; its Speed is "" while players make them themselves.
	Games BlitzGameSettings
}

// BlitzEntrant is one sign-up: a member in an edition. Name, Player (the ratings' spelling, "" for a player
// they do not know), DiscordName, DiscordID (their Discord sign-in's user id), Email, Zone and Country are the
// member's; DiscordName, DiscordID and Email are "" when read for the site. Status is active (in) or dropped; an entrant is added active. Skips are the rounds they
// skip or skipped, in order (for the site, the published ones). To add one, give MemberID (with any details to
// save on the member), or a Name with the details a new member needs.
type BlitzEntrant struct {
	ID, MemberID                                                       int64
	Name, Player, DiscordName, DiscordID, Email, Zone, Country, Status string
	Skips                                                              []int
	// StartingRank is the Dutch system's starting rank, fixed when round 1 was paired; 0 before.
	StartingRank int
}

// BlitzEdition is an edition with its entrants, in sign-up order, its rounds (the published ones, for the site)
// and, for admin, its organisers in the order added and its own thread text (nil until set).
type BlitzEdition struct {
	BlitzEditionRow
	Entrants   []BlitzEntrant
	Rounds     []BlitzRound
	Organisers []BlitzOrganiser
	ThreadText *BlitzThreadText
}

// BlitzEntrantChange is what admin may change on an entrant: its status, or the member's Discord name, email,
// zone and country; a nil field is left as it is.
type BlitzEntrantChange struct {
	DiscordName, Email, Zone, Country, Status *string
}

// ErrNoBlitzEdition means no edition of a blitz series has that slug and label.
var ErrNoBlitzEdition = errors.New("no such edition of a blitz tournament")

// ErrNoBlitzEntrant means no entrant of the edition has that id.
var ErrNoBlitzEntrant = errors.New("no such entrant")

// ErrBadBlitzFormat means Swiss rounds outside 1 to 30, or a knockout not of 0, 2, 4, 8, 16 or 32 players.
var ErrBadBlitzFormat = errors.New("a blitz format is 1 to 30 Swiss rounds and a knockout of 0, 2, 4, 8, 16 or 32 players")

// ErrBlitzFormatLocked means the format cannot change once the knockout has a round.
var ErrBlitzFormatLocked = errors.New("the format cannot change once the knockout has started")

// ErrBlitzThirdPlaceLocked means the third-place match cannot be turned on or off once the final round is paired.
var ErrBlitzThirdPlaceLocked = errors.New("the third-place match cannot change once the final is paired")

// ErrBlitzPointsLocked means the points cannot change once the knockout has a round.
var ErrBlitzPointsLocked = errors.New("the points cannot change once the knockout has started")

// ErrBadBlitzEntrant means an entrant without a name or a time zone, or a name or Discord name over 100 characters.
var ErrBadBlitzEntrant = errors.New("an entrant has a name and a Discord name of at most 100 characters, and a time zone")

// ErrBadBlitzStatus means a status other than active or dropped.
var ErrBadBlitzStatus = errors.New("an entrant is active or dropped")

// BlitzEntrantExistsError means names already in the edition, in any case: these.
type BlitzEntrantExistsError struct{ Names []string }

func (e *BlitzEntrantExistsError) Error() string {
	return "already entered: " + strings.Join(e.Names, ", ")
}

// BlitzNoCGEError names the members an admin tried to enter who do not sign in with CGE.
type BlitzNoCGEError struct{ Names []string }

func (e *BlitzNoCGEError) Error() string {
	return "no CGE sign-in, so they cannot enter: " + strings.Join(e.Names, ", ")
}

// Unwrap makes a *BlitzNoCGEError an ErrNoCGESignIn.
func (e *BlitzNoCGEError) Unwrap() error { return ErrNoCGESignIn }

var blitzStatuses = []string{"active", "dropped"}

// blitzChampionOf is the username of the winner of edition t's published final, the knockout round with one
// match beside any third-place match, or null until both have a winner.
const blitzChampionOf = `(SELECT mm.tta_name FROM blitz_rounds r JOIN blitz_matches m ON m.round_id = r.round_id
	JOIN blitz_entries x ON x.entry_id = CASE m.result WHEN 'a' THEN m.entry_a ELSE m.entry_b END
	JOIN members mm ON mm.member_id = x.member_id
	WHERE r.tournament_id = t.tournament_id AND r.kind = 'knockout' AND r.published_at IS NOT NULL AND m.result IN ('a', 'b') AND NOT m.third_place
	  AND NOT EXISTS (SELECT 1 FROM blitz_matches o WHERE o.round_id = r.round_id AND o.match_id <> m.match_id AND NOT o.third_place)
	  AND NOT EXISTS (SELECT 1 FROM blitz_matches o WHERE o.round_id = r.round_id AND o.third_place AND o.result IS DISTINCT FROM 'a' AND o.result IS DISTINCT FROM 'b'))`

// blitzChampion returns the edition's champion, nil while its final has no winner.
func blitzChampion(ctx context.Context, tx pgx.Tx, edID int64) (*string, error) {
	var champion *string
	if err := tx.QueryRow(ctx, "SELECT "+blitzChampionOf+" FROM tournaments t WHERE t.tournament_id = $1", edID).Scan(&champion); err != nil {
		return nil, fmt.Errorf("finding the champion: %w", err)
	}
	return champion, nil
}

// blitzEditionRows lists blitz editions, the series' hidden ones too unless public, narrowed to one edition when
// slug is given. Newest edition first within a series.
func blitzEditionRows(ctx context.Context, db conn, public bool, slug, edition string) ([]BlitzEditionRow, error) {
	fide := blitz.FIDEScoring
	rows, err := db.Query(ctx, `
		SELECT s.slug, s.name, t.label, coalesce(e.swiss_rounds, $4), coalesce(e.knockout_size, $5), coalesce(e.third_place, false),
		       coalesce(e.points_win, $6), coalesce(e.points_draw, $7), coalesce(e.points_loss, $8), coalesce(e.points_forfeit_win, $9),
		       coalesce(e.points_forfeit_loss, $10), coalesce(e.points_bye, $11), coalesce(e.points_skip, $12),
		       coalesce(e.pairing_first, $13), coalesce(e.pairing_later, $14), coalesce(e.pairing_first_order, $15),
		       coalesce(e.pairing_later_order, $16), coalesce(e.ranks_fixed_by, ''),
		       coalesce(e.cge_speed, ''), coalesce(e.cge_card_set, $17), coalesce(e.cge_rules, $18), e.cge_reserve_seconds, coalesce(e.ready_minutes, $19),
		       (SELECT count(*) FROM blitz_entries x WHERE x.tournament_id = t.tournament_id AND x.status = 'active')::int,
		       (SELECT count(*) FROM blitz_entries x WHERE x.tournament_id = t.tournament_id AND x.status = 'dropped')::int,
		       (SELECT max(r.number) FROM blitz_rounds r WHERE r.tournament_id = t.tournament_id AND r.published_at IS NOT NULL),
		       (SELECT max(r.number) FROM blitz_rounds r WHERE r.tournament_id = t.tournament_id),
		       (SELECT count(*) FROM blitz_rounds r JOIN blitz_matches m USING (round_id) JOIN blitz_match_games g USING (match_id)
		        WHERE r.tournament_id = t.tournament_id AND g.report = 'flagged')::int,
		       `+blitzChampionOf+`,
		       EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t.tournament_id AND r.kind = 'knockout' AND r.published_at IS NOT NULL),
		       s.bracket, s.visible, `+signUpsColumns+`
		FROM series s JOIN tournaments t USING (series_id)
		LEFT JOIN blitz_editions e ON e.tournament_id = t.tournament_id
		WHERE s.blitz AND (s.visible OR NOT $1) AND ($2 = '' OR (s.slug = $2 AND t.label = $3))
		ORDER BY s.name, coalesce(substring(t.label FROM '^[0-9]+')::int, -1) DESC, t.label DESC`,
		public, slug, edition, DefaultBlitzFormat.SwissRounds, DefaultBlitzFormat.KnockoutSize, fide.Win, fide.Draw, fide.Loss, fide.ForfeitWin,
		fide.ForfeitLoss, fide.Bye, fide.Skip, DefaultBlitzPairing.First, DefaultBlitzPairing.Later, DefaultBlitzPairing.FirstOrder, DefaultBlitzPairing.LaterOrder,
		DefaultBlitzGames.CardSet, DefaultBlitzGames.Rules, DefaultBlitzGames.ReadyMinutes)
	if err != nil {
		return nil, fmt.Errorf("listing blitz editions: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BlitzEditionRow, error) {
		var r BlitzEditionRow
		p := &r.Points
		dest := []any{&r.Slug, &r.Name, &r.Edition, &r.Format.SwissRounds, &r.Format.KnockoutSize, &r.Format.ThirdPlace, &p.Win, &p.Draw, &p.Loss, &p.ForfeitWin,
			&p.ForfeitLoss, &p.Bye, &p.Skip, &r.Pairing.First, &r.Pairing.Later, &r.Pairing.FirstOrder, &r.Pairing.LaterOrder, &r.RanksFixedBy,
			&r.Games.Speed, &r.Games.CardSet, &r.Games.Rules, &r.Games.ReserveSeconds, &r.Games.ReadyMinutes, &r.Entrants, &r.Dropped, &r.Round, &r.PairedRound, &r.Flagged, &r.Champion, &r.Knockout, &r.Bracket, &r.Shown}
		err := row.Scan(append(dest, r.SignUps.into()...)...)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("listing blitz editions: %w", err)
	}
	return out, nil
}

// memberDiscordID is member m's Discord user id, from the Discord sign-in of an account linked to them that was used
// last, or empty for none.
const memberDiscordID = `coalesce((SELECT l.subject FROM accounts a JOIN logins l USING (account_id)
	WHERE a.member_id = m.member_id AND l.provider = 'discord' ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC LIMIT 1), '')`

// blitzEdition reads one edition and its entrants, with Discord names, ids and emails for admin only.
func blitzEdition(ctx context.Context, db conn, public bool, slug, edition string) (BlitzEdition, error) {
	rows, err := blitzEditionRows(ctx, db, public, slug, edition)
	if err != nil {
		return BlitzEdition{}, err
	}
	if len(rows) == 0 {
		return BlitzEdition{}, ErrNoBlitzEdition
	}
	got := BlitzEdition{BlitzEditionRow: rows[0], Entrants: []BlitzEntrant{}}
	discord, discordID, email := "m.discord_name", memberDiscordID, "m.email"
	if public {
		discord, discordID, email = "''", "''", "''"
	}
	// The public role may not read a member's Discord name, id or email, so those columns are named only for admin.
	entrants, err := db.Query(ctx, `
		SELECT x.entry_id, x.member_id, m.tta_name, coalesce(p.name, ''), `+discord+`, `+discordID+`, `+email+`, m.zone, coalesce(m.country_code, ''), x.status,
		       coalesce(x.starting_rank, 0)
		FROM blitz_entries x JOIN members m USING (member_id) LEFT JOIN players p ON p.player_id = m.player_id
		JOIN tournaments t ON t.tournament_id = x.tournament_id JOIN series s USING (series_id)
		WHERE s.slug = $1 AND t.label = $2
		ORDER BY x.joined_at, x.entry_id`, slug, edition)
	if err != nil {
		return BlitzEdition{}, fmt.Errorf("reading %s %s's entrants: %w", slug, edition, err)
	}
	got.Entrants, err = pgx.CollectRows(entrants, func(row pgx.CollectableRow) (BlitzEntrant, error) {
		var e BlitzEntrant
		return e, row.Scan(&e.ID, &e.MemberID, &e.Name, &e.Player, &e.DiscordName, &e.DiscordID, &e.Email, &e.Zone, &e.Country, &e.Status, &e.StartingRank)
	})
	if err != nil {
		return BlitzEdition{}, fmt.Errorf("reading %s %s's entrants: %w", slug, edition, err)
	}
	skips, err := blitzSkips(ctx, db, public, slug, edition)
	if err != nil {
		return BlitzEdition{}, err
	}
	for i := range got.Entrants {
		got.Entrants[i].Skips = skips[got.Entrants[i].ID]
	}
	if got.Rounds, err = blitzRounds(ctx, db, public, slug, edition); err != nil {
		return BlitzEdition{}, err
	}
	if public {
		return got, nil
	}
	if got.Organisers, err = blitzOrganisers(ctx, db, slug, edition); err != nil {
		return BlitzEdition{}, err
	}
	if got.ThreadText, err = blitzThreadText(ctx, db, slug, edition); err != nil {
		return BlitzEdition{}, err
	}
	return got, nil
}

// BlitzEditions lists every edition of every blitz series for admin.
func (a *AdminStore) BlitzEditions(ctx context.Context) ([]BlitzEditionRow, error) {
	return blitzEditionRows(ctx, a.pool, false, "", "")
}

// BlitzEdition reads an edition and all its entrants for admin, or ErrNoBlitzEdition.
func (a *AdminStore) BlitzEdition(ctx context.Context, slug, edition string) (BlitzEdition, error) {
	return blitzEdition(ctx, a.pool, false, slug, edition)
}

// BlitzEditions lists every edition of every shown blitz series for the site.
func (r *RatingsReader) BlitzEditions(ctx context.Context) ([]BlitzEditionRow, error) {
	return blitzEditionRows(ctx, r.pool, true, "", "")
}

// BlitzEdition reads a shown edition for the site, with its entrants (no Discord names or emails), its published
// rounds and their results, or ErrNoBlitzEdition.
func (r *RatingsReader) BlitzEdition(ctx context.Context, slug, edition string) (BlitzEdition, error) {
	return blitzEdition(ctx, r.pool, true, slug, edition)
}

// inBlitzEdition runs fn in one transaction with the id of slug's blitz edition, or returns ErrNoBlitzEdition.
func (a *AdminStore) inBlitzEdition(ctx context.Context, slug, edition string, fn func(tx pgx.Tx, editionID int64) error) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		return fn(tx, id)
	})
}

// blitzEditionID finds the edition, and gives it its row when it has none yet, or returns ErrNoBlitzEdition.
func blitzEditionID(ctx context.Context, tx pgx.Tx, slug, edition string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		SELECT t.tournament_id FROM tournaments t JOIN series s USING (series_id)
		WHERE s.slug = $1 AND t.label = $2 AND s.blitz`, slug, edition).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoBlitzEdition
	}
	if err != nil {
		return 0, fmt.Errorf("finding blitz edition %s %s: %w", slug, edition, err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) VALUES ($1, $2, $3)
		ON CONFLICT (tournament_id) DO NOTHING`, id, DefaultBlitzFormat.SwissRounds, DefaultBlitzFormat.KnockoutSize); err != nil {
		return 0, fmt.Errorf("setting up blitz edition %s %s: %w", slug, edition, err)
	}
	return id, nil
}

// SetBlitzFormat sets an edition's format: its rounds until its knockout has a round, its third-place match until its
// final round has been paired. It returns ErrBadBlitzFormat, ErrBlitzFormatLocked, ErrBlitzThirdPlaceLocked or
// ErrNoBlitzEdition.
func (a *AdminStore) SetBlitzFormat(ctx context.Context, slug, edition string, f BlitzFormat) error {
	if err := checkBlitzFormat(f); err != nil {
		return err
	}
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, id int64) error {
		var was BlitzFormat
		var final bool
		if err := tx.QueryRow(ctx, "SELECT swiss_rounds, knockout_size, third_place FROM blitz_editions WHERE tournament_id = $1 FOR UPDATE",
			id).Scan(&was.SwissRounds, &was.KnockoutSize, &was.ThirdPlace); err != nil {
			return fmt.Errorf("setting %s %s's format: %w", slug, edition, err)
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM blitz_rounds WHERE tournament_id = $1 AND kind = 'knockout' AND number >= $2)`,
			id, was.SwissRounds+blitz.KnockoutRounds(was.KnockoutSize)).Scan(&final); err != nil {
			return fmt.Errorf("setting %s %s's format: %w", slug, edition, err)
		}
		started, err := knockoutStarted(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("setting %s %s's format: %w", slug, edition, err)
		}
		if err := formatLock(was, f, started, final); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE blitz_editions SET swiss_rounds = $2, knockout_size = $3, third_place = $4 WHERE tournament_id = $1",
			id, f.SwissRounds, f.KnockoutSize, f.ThirdPlace); err != nil {
			return fmt.Errorf("setting %s %s's format: %w", slug, edition, err)
		}
		return nil
	})
}

// knockoutStarted says whether edition id's knockout has a round, draft or published.
func knockoutStarted(ctx context.Context, tx pgx.Tx, id int64) (bool, error) {
	var started bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_rounds WHERE tournament_id = $1 AND kind = 'knockout')", id).Scan(&started)
	return started, err
}

// SetBlitzPoints sets what each outcome of an edition is worth (checked by the caller) until its knockout has a
// round, or returns ErrBlitzPointsLocked or ErrNoBlitzEdition.
func (a *AdminStore) SetBlitzPoints(ctx context.Context, slug, edition string, s blitz.Scoring) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, id int64) error {
		switch started, err := knockoutStarted(ctx, tx, id); {
		case err != nil:
			return fmt.Errorf("setting %s %s's points: %w", slug, edition, err)
		case started:
			return ErrBlitzPointsLocked
		}
		if _, err := tx.Exec(ctx, `
			UPDATE blitz_editions SET points_win = $2, points_draw = $3, points_loss = $4, points_forfeit_win = $5,
			       points_forfeit_loss = $6, points_bye = $7, points_skip = $8
			WHERE tournament_id = $1`, id, s.Win, s.Draw, s.Loss, s.ForfeitWin, s.ForfeitLoss, s.Bye, s.Skip); err != nil {
			return fmt.Errorf("setting %s %s's points: %w", slug, edition, err)
		}
		return nil
	})
}

// SetBlitzPairing sets how an edition's Swiss rounds are paired, at any time, except that once round 1 has fixed the
// starting ranks an order may only be what fixed them or random; or returns ErrBadBlitzPairing, ErrBlitzRanksFixed
// or ErrNoBlitzEdition.
func (a *AdminStore) SetBlitzPairing(ctx context.Context, slug, edition string, p BlitzPairing) error {
	if err := checkBlitzPairing(p); err != nil {
		return err
	}
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, id int64) error {
		var fixedBy string
		if err := tx.QueryRow(ctx, "SELECT coalesce(ranks_fixed_by, '') FROM blitz_editions WHERE tournament_id = $1", id).Scan(&fixedBy); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("setting %s %s's pairing: %w", slug, edition, err)
		}
		if err := pairingClash(p, fixedBy); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE blitz_editions SET pairing_first = $2, pairing_later = $3, pairing_first_order = $4, pairing_later_order = $5
			WHERE tournament_id = $1`, id, p.First, p.Later, p.FirstOrder, p.LaterOrder); err != nil {
			return fmt.Errorf("setting %s %s's pairing: %w", slug, edition, err)
		}
		return nil
	})
}

// SetBlitzStartingRanks gives the entries named their starting ranks (1 the top), the other entries' kept, and
// records what fixed them (fixedBy: "rating" or "lot") unless already recorded; or returns ErrNoBlitzEdition. A rank
// below 1 is an error.
func (a *AdminStore) SetBlitzStartingRanks(ctx context.Context, slug, edition string, ranks map[int64]int, fixedBy string) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, id int64) error {
		if _, err := tx.Exec(ctx, "UPDATE blitz_editions SET ranks_fixed_by = coalesce(ranks_fixed_by, nullif($2, '')) WHERE tournament_id = $1", id, fixedBy); err != nil {
			return fmt.Errorf("setting %s %s's starting ranks: %w", slug, edition, err)
		}
		for entry, rank := range ranks {
			if _, err := tx.Exec(ctx, "UPDATE blitz_entries SET starting_rank = $3 WHERE entry_id = $1 AND tournament_id = $2", entry, id, rank); err != nil {
				return fmt.Errorf("setting %s %s's starting ranks: %w", slug, edition, err)
			}
		}
		return nil
	})
}

// given is a detail an entrant gives for its member, or nil for one left empty.
func given(detail string) *string {
	if detail == "" {
		return nil
	}
	return &detail
}

// entrantMember finds the member an entrant names: by MemberID, saving the details the entrant gives, else by
// Name without case, else a new member with the entrant's details. A banned member is ErrMemberBanned.
func entrantMember(ctx context.Context, tx pgx.Tx, e BlitzEntrant) (id int64, name string, err error) {
	var banned bool
	switch {
	case e.MemberID > 0:
		err = tx.QueryRow(ctx, "SELECT member_id, tta_name, banned FROM members WHERE member_id = $1", e.MemberID).Scan(&id, &name, &banned)
	default:
		err = tx.QueryRow(ctx, "SELECT member_id, tta_name, banned FROM members WHERE lower(tta_name) = lower($1)", e.Name).Scan(&id, &name, &banned)
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows) && e.MemberID > 0:
		return 0, "", ErrNoMember
	case errors.Is(err, pgx.ErrNoRows):
		m := Member{Name: e.Name, DiscordName: e.DiscordName, Email: e.Email, Zone: e.Zone, Country: e.Country}
		if !validMember(&m) {
			return 0, "", ErrBadMember
		}
		id, err = addMember(ctx, tx, m)
		if err != nil {
			return 0, "", err
		}
		return id, m.Name, nil
	case err != nil:
		return 0, "", fmt.Errorf("finding a member: %w", err)
	case banned:
		return 0, "", fmt.Errorf("%w: %s", ErrMemberBanned, name)
	}
	c := MemberChange{DiscordName: given(e.DiscordName), Email: given(e.Email), Country: given(e.Country), Zone: given(e.Zone)}
	if e.MemberID > 0 && (c.DiscordName != nil || c.Email != nil || c.Country != nil || c.Zone != nil) {
		if err := setMember(ctx, tx, id, c); err != nil {
			return 0, "", err
		}
	}
	return id, name, nil
}

// AddBlitzEntrants enters members in an edition, all or none, whatever its player limit, and returns the entries'
// ids in order. An entrant names a member by id or by name; an unknown name makes a member with the entrant's
// details. A member already in the edition, or twice in the list, is a *BlitzEntrantExistsError naming each; a banned
// one is ErrMemberBanned; one without a CGE sign-in (a new member has none) is a *BlitzNoCGEError naming each.
func (a *AdminStore) AddBlitzEntrants(ctx context.Context, slug, edition string, entrants []BlitzEntrant) ([]int64, error) {
	if err := cleanEntrants(entrants); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(entrants))
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		seen := map[int64]bool{}
		var twice, unconnected []string
		for _, e := range entrants {
			memberID, name, err := entrantMember(ctx, tx, e)
			if err != nil {
				return err
			}
			var cge bool
			if err := tx.QueryRow(ctx, "SELECT member_signs_in_with_cge($1)", memberID).Scan(&cge); err != nil {
				return fmt.Errorf("checking %s's CGE sign-in: %w", name, err)
			}
			if !cge {
				unconnected = append(unconnected, name)
				continue
			}
			var in bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_entries WHERE tournament_id = $1 AND member_id = $2)", id, memberID).Scan(&in); err != nil {
				return fmt.Errorf("checking %s %s's entrants: %w", slug, edition, err)
			}
			if in || seen[memberID] {
				twice = append(twice, name)
				continue
			}
			seen[memberID] = true
			var got int64
			if err := tx.QueryRow(ctx, "INSERT INTO blitz_entries (tournament_id, member_id) VALUES ($1, $2) RETURNING entry_id",
				id, memberID).Scan(&got); err != nil {
				return fmt.Errorf("adding an entrant to %s %s: %w", slug, edition, err)
			}
			ids = append(ids, got)
		}
		if len(twice) > 0 {
			slices.Sort(twice)
			return &BlitzEntrantExistsError{Names: twice}
		}
		if len(unconnected) > 0 {
			slices.Sort(unconnected)
			return &BlitzNoCGEError{Names: unconnected}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// Candidate is someone admin may add or enter: a member, with their details, or a player the ratings know who is
// no member yet (MemberID 0, Name the ratings' spelling, their country where known, no zone).
type Candidate struct {
	MemberID                                        int64
	Name, Player, DiscordName, Email, Country, Zone string
	Banned                                          bool
	// CGE is whether the member signs in with CGE, as entering an edition needs: never for a player who is no member.
	CGE bool
}

// candidates finds up to limit members and players the ratings know who are no member, whose name, or ratings
// spelling, holds q in any case; members of the edition editionID (none for 0) are left out. The name itself comes
// first, then names starting with q, then the rest; people with an account or in an edition before the rest, then
// by name.
func candidates(ctx context.Context, db conn, editionID int64, q string, limit int) ([]Candidate, error) {
	rows, err := db.Query(ctx, `
		WITH people AS (
			SELECT m.member_id, m.tta_name AS name, coalesce(p.name, '') AS player, m.discord_name, m.email,
			       coalesce(m.country_code, '') AS country, m.zone, m.banned, member_signs_in_with_cge(m.member_id) AS cge,
			       EXISTS (SELECT 1 FROM accounts a WHERE a.member_id = m.member_id)
			         OR EXISTS (SELECT 1 FROM blitz_entries e WHERE e.member_id = m.member_id) AS known
			FROM members m LEFT JOIN players p ON p.player_id = m.player_id
			WHERE NOT EXISTS (SELECT 1 FROM blitz_entries e WHERE e.tournament_id = $1 AND e.member_id = m.member_id)
			UNION ALL
			SELECT 0, p.name, p.name, '', '', '', '', false, false, false
			FROM players p
			WHERE NOT EXISTS (SELECT 1 FROM members m WHERE m.player_id = p.player_id OR lower(m.tta_name) = lower(p.name))
		)
		SELECT member_id, name, player, discord_name, email, country, zone, banned, cge FROM people
		WHERE strpos(lower(name), lower($2)) > 0 OR strpos(lower(player), lower($2)) > 0
		ORDER BY CASE WHEN lower($2) IN (lower(name), lower(player)) THEN 0
		              WHEN starts_with(lower(name), lower($2)) OR starts_with(lower(player), lower($2)) THEN 1
		              ELSE 2 END,
		         NOT known, lower(name), member_id
		LIMIT $3`, editionID, q, limit)
	if err != nil {
		return nil, fmt.Errorf("finding people: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Candidate, error) {
		var c Candidate
		err := row.Scan(&c.MemberID, &c.Name, &c.Player, &c.DiscordName, &c.Email, &c.Country, &c.Zone, &c.Banned, &c.CGE)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("finding people: %w", err)
	}
	return found, nil
}

// People finds up to limit members and players the ratings know who are no member, whose name holds q; see
// candidates for the order.
func (a *AdminStore) People(ctx context.Context, q string, limit int) ([]Candidate, error) {
	return candidates(ctx, a.pool, 0, q, limit)
}

// BlitzCandidates is People for an edition: the members already in it are left out. It returns ErrNoBlitzEdition
// for no such edition.
func (a *AdminStore) BlitzCandidates(ctx context.Context, slug, edition, q string, limit int) ([]Candidate, error) {
	var found []Candidate
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		found, err = candidates(ctx, tx, id, q, limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	return found, nil
}

// SetBlitzEntrant changes an entrant's status, or the member's Discord name, email, zone or country, or returns
// ErrNoBlitzEdition, ErrNoBlitzEntrant, ErrBadBlitzStatus, ErrBadMember, or, for dropping, ErrBlitzEntrantNotPlayed
// for someone with no result and no bye in a published round and ErrBlitzEntrantSkipping for someone skipping the
// next round.
func (a *AdminStore) SetBlitzEntrant(ctx context.Context, slug, edition string, id int64, c BlitzEntrantChange) error {
	if err := checkBlitzStatus(c.Status); err != nil {
		return err
	}
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		if c.Status != nil && *c.Status == "dropped" {
			played, err := blitzEntrantPlayed(ctx, tx, edID, id)
			if err != nil {
				return err
			}
			if !played {
				var known bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_entries WHERE entry_id = $1 AND tournament_id = $2)", id, edID).Scan(&known); err != nil {
					return fmt.Errorf("checking an entrant of %s %s: %w", slug, edition, err)
				}
				if known {
					return ErrBlitzEntrantNotPlayed
				}
			}
			switch skipping, err := skippingNext(ctx, tx, edID, id); {
			case err != nil:
				return err
			case skipping:
				return ErrBlitzEntrantSkipping
			}
		}
		var memberID int64
		err := tx.QueryRow(ctx, "UPDATE blitz_entries SET status = coalesce($3, status) WHERE entry_id = $1 AND tournament_id = $2 RETURNING member_id",
			id, edID, c.Status).Scan(&memberID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoBlitzEntrant
		}
		if err != nil {
			return fmt.Errorf("changing an entrant of %s %s: %w", slug, edition, err)
		}
		if c.DiscordName == nil && c.Email == nil && c.Zone == nil && c.Country == nil {
			return nil
		}
		return setMember(ctx, tx, memberID, MemberChange{DiscordName: c.DiscordName, Email: c.Email, Zone: c.Zone, Country: c.Country})
	})
}

// blitzEntrantPlayed says whether an entrant has played: a match with a result, or a bye in a published round.
func blitzEntrantPlayed(ctx context.Context, tx pgx.Tx, edID, id int64) (bool, error) {
	var played bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
		               WHERE r.tournament_id = $1 AND (m.entry_a = $2 OR m.entry_b = $2)
		                 AND (m.result IS NOT NULL OR (m.entry_b IS NULL AND r.published_at IS NOT NULL)))`, edID, id).Scan(&played); err != nil {
		return false, fmt.Errorf("checking whether entrant %d played: %w", id, err)
	}
	return played, nil
}

// RemoveBlitzEntrant removes an entrant who has not played, taking them out of the Swiss matches they are paired
// in (their opponent is left unpaired); before round 1 is paired their place goes to the first waiting player at
// now. It returns ErrNoBlitzEdition, ErrNoBlitzEntrant, ErrBlitzEntrantPlayed, or ErrBlitzEntrantInKnockout.
func (a *AdminStore) RemoveBlitzEntrant(ctx context.Context, slug, edition string, id int64, now time.Time) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		var known, knockout bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM blitz_entries WHERE entry_id = $2 AND tournament_id = $1),
			       EXISTS (SELECT 1 FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
			               WHERE r.tournament_id = $1 AND r.kind = 'knockout' AND (m.entry_a = $2 OR m.entry_b = $2))`, edID, id).Scan(&known, &knockout); err != nil {
			return fmt.Errorf("removing an entrant of %s %s: %w", slug, edition, err)
		}
		if !known {
			return ErrNoBlitzEntrant
		}
		played, err := blitzEntrantPlayed(ctx, tx, edID, id)
		if err != nil {
			return err
		}
		if err := removalRefusal(known, played, knockout); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM blitz_matches m USING blitz_rounds r
			WHERE m.round_id = r.round_id AND r.tournament_id = $1 AND (m.entry_a = $2 OR m.entry_b = $2)`, edID, id); err != nil {
			return fmt.Errorf("unpairing an entrant of %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_entries WHERE entry_id = $1", id); err != nil {
			return fmt.Errorf("removing an entrant of %s %s: %w", slug, edition, err)
		}
		if _, err := tx.Exec(ctx, "SELECT blitz_fill($1, $2)", edID, now); err != nil {
			return fmt.Errorf("filling %s %s's place: %w", slug, edition, err)
		}
		return queueEditionReplacedThreads(ctx, tx, edID)
	})
}

// checkBlitzFormat refuses a format of fewer than 1 or more than 30 Swiss rounds, or a knockout of a size not 0
// (none), 2, 4, 8, 16 or 32.
func checkBlitzFormat(f BlitzFormat) error {
	if f.SwissRounds < 1 || f.SwissRounds > 30 || !slices.Contains([]int{0, 2, 4, 8, 16, 32}, f.KnockoutSize) {
		return ErrBadBlitzFormat
	}
	return nil
}

// formatLock refuses changing was to f: the rounds or knockout size once the knockout started, the third place
// match once the final is paired.
func formatLock(was, f BlitzFormat, started, final bool) error {
	switch {
	case started && (f.SwissRounds != was.SwissRounds || f.KnockoutSize != was.KnockoutSize):
		return ErrBlitzFormatLocked
	case final && f.ThirdPlace != was.ThirdPlace:
		return ErrBlitzThirdPlaceLocked
	}
	return nil
}

// checkBlitzPairing refuses a pairing with a method or order not offered.
func checkBlitzPairing(p BlitzPairing) error {
	if !slices.Contains(BlitzFirstMethods, p.First) || !slices.Contains(BlitzLaterMethods, p.Later) ||
		!slices.Contains(BlitzOrders, p.FirstOrder) || !slices.Contains(BlitzOrders, p.LaterOrder) {
		return ErrBadBlitzPairing
	}
	return nil
}

// pairingClash refuses an order other than the one that fixed the starting ranks (fixedBy, "" while unfixed) or
// random.
func pairingClash(p BlitzPairing, fixedBy string) error {
	for _, o := range []string{p.FirstOrder, p.LaterOrder} {
		if fixedBy != "" && o != "random" && o != fixedBy {
			return fmt.Errorf("%w: by %s, when round 1 was paired, so an order is %s or random; delete the edition's rounds to fix them again", ErrBlitzRanksFixed, fixedBy, fixedBy)
		}
	}
	return nil
}

// cleanEntrants trims entrants' names in place and refuses one with neither a member nor a name.
func cleanEntrants(entrants []BlitzEntrant) error {
	for i := range entrants {
		entrants[i].Name = strings.TrimSpace(entrants[i].Name)
		if entrants[i].MemberID <= 0 && entrants[i].Name == "" {
			return ErrBadBlitzEntrant
		}
	}
	return nil
}

// removalRefusal refuses removing an entrant who is unknown, has played, or is in a knockout match, in that order.
func removalRefusal(known, played, knockout bool) error {
	switch {
	case !known:
		return ErrNoBlitzEntrant
	case played:
		return ErrBlitzEntrantPlayed
	case knockout:
		return ErrBlitzEntrantInKnockout
	}
	return nil
}

// checkBlitzStatus refuses an entrant status other than active or dropped; nil leaves it unchanged.
func checkBlitzStatus(status *string) error {
	if status != nil && !slices.Contains(blitzStatuses, *status) {
		return ErrBadBlitzStatus
	}
	return nil
}
