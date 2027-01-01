// Player sign-in through the api's player login: an account for each player, a login for each way they sign in,
// its sessions, and a linked member's own country and zone. Admin's side is in logins.go.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SessionLife is how long a session lasts unused; using it starts the time again.
const SessionLife = 30 * 24 * time.Hour

// sessionRenewal is how often a session in use is renewed, so that a page view is not a write.
const sessionRenewal = 24 * time.Hour

// Identity is who a provider says signed in: their id there, their names there, and for Microsoft or Google the email
// address it vouches for, if any.
type Identity struct {
	Provider, Subject, Username, DisplayName string
	Email                                    string
	// OwnsExpansion is whether CGE says the player owns the New Leaders & Wonders expansion; nil when it does not say.
	OwnsExpansion *bool
}

// Account is a signed-in player as the site shows them: their account, their names where this session signed in,
// the member they are linked to, their role in admin, if any, their country and zone (the member's once linked,
// until then those they gave, Unknown for no zone), and their member's ban and its reason.
type Account struct {
	ID int64
	// LoginID is the login this session signed in by; Logins are every way into the account, by provider.
	LoginID                 int64
	Logins                  []LoginName
	Provider                string
	Username                string
	DisplayName             string
	Member                  *LinkedMember
	AdminRole               string
	Country                 string
	Zone                    string
	Banned                  bool
	BanReason               string
	UnseenMovies            int
	PulseAchievementsSeenAt *time.Time
	// UnseenNews counts the news the player has missed: published since NewsSeenAt, their last visit to the news page
	// (or the account's making), and neither dismissed nor the banner they closed; DismissedBanner is that banner.
	UnseenNews      int
	NewsSeenAt      time.Time
	DismissedBanner *int64
	RatingDecimals  int
	RatingDelta     string
	// Language is the language the player chose for the site (en, fr or zh-Hans), or empty.
	Language string
}

// LoginName is a way into an account: its provider, the names there, and the address we may write to through it, if
// any.
type LoginName struct {
	Provider    string `json:"provider"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	// OwnsExpansion is Identity's, as of the last sign-in this way.
	OwnsExpansion *bool `json:"owns_expansion"`
}

// LinkedMember is the member an account is linked to: their TTA username, and the ratings' spelling and player id
// when they have played (PlayerID 0 when not).
type LinkedMember struct {
	ID       int64
	Name     string
	Player   string
	PlayerID int64
}

// ErrLastLogin means a player cannot remove their only way in: Delete account removes it with the account.
var ErrLastLogin = errors.New("the only way in cannot be removed")

// ErrNoSession means the session is unknown or has ended.
var ErrNoSession = errors.New("no such session")

// ErrNameLinked means the member a TTA username names is linked to another account already.
var ErrNameLinked = errors.New("that TTA username is linked to another account already")

// ErrLinkedToOther means the account is linked to a member other than the one its CGE login names.
var ErrLinkedToOther = errors.New("the account is linked to another member")

// ErrBadLinkName means a TTA username asked for is empty or over 100 characters.
var ErrBadLinkName = errors.New("a TTA username has 1 to 100 characters")

// ErrBadPreference means a rating display preference is missing or not an allowed value.
var ErrBadPreference = errors.New("rating decimals must be 0 or 1, rating delta none, last_update, month, quarter or year, and language en, fr or zh-Hans")

// ErrPlayerLoginTooStrong means the player login can change more than sign-in needs.
var ErrPlayerLoginTooStrong = errors.New("the player login can change more than sign-in needs")

// PlayerStore signs players in, as the ratings_player login.
type PlayerStore struct {
	pool *pgxpool.Pool
}

// NewPlayerStore returns a store on the player login's pool.
func NewPlayerStore(pool *pgxpool.Pool) *PlayerStore {
	return &PlayerStore{pool: pool}
}

// CheckLimits returns ErrPlayerLoginTooStrong if the pool's role is a superuser, can create tables, can write
// games, players, admins or more of a member than their country and zone, can read a member's email, can delete
// a login or an account, or can link or fill an account by its id. The api calls it at start, so a misconfigured
// login refuses to serve.
func (s *PlayerStore) CheckLimits(ctx context.Context) error {
	var tooStrong bool
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
			OR has_schema_privilege('public', 'CREATE')
			OR has_table_privilege('games', 'INSERT, UPDATE, DELETE, TRUNCATE')
			OR has_table_privilege('seats', 'INSERT, UPDATE, DELETE, TRUNCATE')
			OR has_table_privilege('players', 'INSERT, UPDATE, DELETE, TRUNCATE')
			OR has_table_privilege('admins', 'INSERT, UPDATE, DELETE, TRUNCATE')
			OR has_table_privilege('members', 'INSERT, DELETE, TRUNCATE')
			OR EXISTS (SELECT FROM pg_attribute a
			           WHERE a.attrelid = 'members'::regclass AND a.attnum > 0 AND NOT a.attisdropped
			             AND a.attname NOT IN ('country_code', 'zone') AND has_column_privilege('members', a.attname, 'UPDATE'))
			OR has_column_privilege('members', 'email', 'SELECT')
			OR has_table_privilege('logins', 'DELETE, TRUNCATE')
			OR has_table_privilege('accounts', 'DELETE, TRUNCATE')
			OR has_function_privilege('link_by_email(bigint, timestamptz)', 'EXECUTE')
			OR has_function_privilege('fill_member_from_logins(bigint)', 'EXECUTE')
			OR has_function_privilege('enter_pending_sign_ups(bigint, timestamptz)', 'EXECUTE')`).Scan(&tooStrong)
	if err != nil {
		return fmt.Errorf("checking the player login's privileges: %w", err)
	}
	if tooStrong {
		return ErrPlayerLoginTooStrong
	}
	return nil
}

// SignIn records id's sign-in at now: a new login with an account of its own, or a known one with its names brought
// up to date, and reports whether the login is new. An account not linked yet, and not unlinked by an admin, is
// linked to the one member whose recorded Discord name or email matches the sign-in, or to the member a CGE login
// names (added when there is none), when no other account is linked to that member. It then starts a session whose token hashes to tokenHash.
func (s *PlayerStore) SignIn(ctx context.Context, id Identity, tokenHash []byte, now time.Time) (bool, error) {
	var first bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		first, err = signIn(ctx, tx, id, tokenHash, now)
		return err
	})
	return first, err
}

// signIn is SignIn inside tx.
func signIn(ctx context.Context, tx pgx.Tx, id Identity, tokenHash []byte, now time.Time) (bool, error) {
	login, account, was, err := knownLogin(ctx, tx, id, now)
	if err != nil {
		return false, err
	}
	first := login == 0
	if first {
		if login, account, err = newLogin(ctx, tx, id, now); err != nil {
			return false, err
		}
	}
	if err := startSession(ctx, tx, login, tokenHash, now); err != nil {
		return false, err
	}
	return first, autoLink(ctx, tx, account, id, was, tokenHash, false, now)
}

// contactEmail is the Microsoft or Google email id vouches for, trimmed and lower-cased, or "" for none or one that is
// not an address.
func contactEmail(id Identity) string {
	e := strings.ToLower(strings.TrimSpace(id.Email))
	if (id.Provider != "microsoft" && id.Provider != "google") || len(e) > 254 || strings.Count(e, "@") != 1 || strings.ContainsAny(e, " \t\r\n") ||
		strings.HasPrefix(e, "@") || strings.HasSuffix(e, "@") {
		return ""
	}
	return e
}

// startSession starts a session at now for login, whose token hashes to tokenHash, and removes every session that
// has ended.
func startSession(ctx context.Context, tx pgx.Tx, login int64, tokenHash []byte, now time.Time) error {
	if _, err := tx.Exec(ctx, "DELETE FROM player_sessions WHERE expires_at <= $1", now); err != nil {
		return fmt.Errorf("removing ended sessions: %w", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO player_sessions (token_hash, login_id, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		tokenHash, login, now, now.Add(SessionLife)); err != nil {
		return fmt.Errorf("starting a session: %w", err)
	}
	return nil
}

// autoLink links account at now by id's Discord name, email address or CGE login, as SignIn describes, and fills its
// member's missing Discord name and email from its logins, linked now or before. session hashes the token of a
// session the account has started, by which the player login's functions find the account. asked is whether the
// player is adding id to their account: a CGE login that cannot link it is then ErrNameLinked or ErrLinkedToOther.
// was is the username id signed in with last time, or empty: a CGE login that has changed renames its member.
func autoLink(ctx context.Context, tx pgx.Tx, account int64, id Identity, was string, session []byte, asked bool, now time.Time) error {
	linked := false
	switch id.Provider {
	case "cge":
		var how string
		if err := tx.QueryRow(ctx, "SELECT link_own_by_cge($1, $2, $3, $4)", session, asked, was, now).Scan(&how); err != nil {
			return fmt.Errorf("linking a sign-in by CGE login: %w", err)
		}
		if err := cgeLinkRefusal(how); asked && err != nil {
			return err
		}
		linked = how == "linked"
	case "discord":
		tag, err := tx.Exec(ctx, `
			UPDATE accounts a SET member_id = m.member_id, linked_how = 'match', linked_at = $3
			FROM (SELECT member_id FROM members
			      WHERE lower(ltrim(btrim(discord_name), '@')) = lower($2)) m
			WHERE a.account_id = $1 AND a.member_id IS NULL AND a.auto_link
			  AND (SELECT count(*) FROM members WHERE lower(ltrim(btrim(discord_name), '@')) = lower($2)) = 1
			  AND NOT EXISTS (SELECT FROM accounts o WHERE o.member_id = m.member_id)`, account, id.Username, now)
		if err != nil {
			return fmt.Errorf("linking a sign-in by Discord name: %w", err)
		}
		linked = tag.RowsAffected() > 0
	case "email":
		if err := tx.QueryRow(ctx, "SELECT link_own_by_email($1, $2)", session, now).Scan(&linked); err != nil {
			return fmt.Errorf("linking a sign-in by email: %w", err)
		}
	}
	if linked {
		if err := moveAccountDetails(ctx, tx, account); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT enter_own_pending_sign_ups($1, $2)", session, now); err != nil {
			return fmt.Errorf("entering a linked account's sign-ups: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, "SELECT fill_own_member($1, $2)", session, now); err != nil {
		return fmt.Errorf("filling a member's details from their logins: %w", err)
	}
	return nil
}

// knownLogin brings the names of id's login up to date and records its sign-in at now, returning the login, its
// account and the username it had until now, or zeros when id has not signed in before.
func knownLogin(ctx context.Context, tx pgx.Tx, id Identity, now time.Time) (login, account int64, was string, err error) {
	err = tx.QueryRow(ctx, `
		WITH old AS (SELECT login_id, username FROM logins WHERE provider = $1 AND subject = $2 FOR UPDATE)
		UPDATE logins l SET username = $3, display_name = $4, email = $5, signed_in_at = $6, owns_expansion = $7
		FROM old WHERE l.login_id = old.login_id
		RETURNING l.login_id, l.account_id, old.username`,
		id.Provider, id.Subject, id.Username, id.DisplayName, contactEmail(id), now, id.OwnsExpansion).Scan(&login, &account, &was)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, "", nil
	}
	if err != nil {
		return 0, 0, "", fmt.Errorf("recording a sign-in: %w", err)
	}
	return login, account, was, nil
}

// newLogin records id's first sign-in at now, returning its login and account. A CGE login joins the account its
// member is linked to when that has no CGE login yet; any other gets a new account, queued to be notified.
func newLogin(ctx context.Context, tx pgx.Tx, id Identity, now time.Time) (login, account int64, err error) {
	var joined *int64
	if id.Provider == "cge" {
		if err := tx.QueryRow(ctx, "SELECT cge_sign_in_account($1)", id.Username).Scan(&joined); err != nil {
			return 0, 0, fmt.Errorf("finding the account a CGE login's member is linked to: %w", err)
		}
	}
	if joined != nil {
		account = *joined
	} else {
		if err := tx.QueryRow(ctx, "INSERT INTO accounts (created_at) VALUES ($1) RETURNING account_id", now).Scan(&account); err != nil {
			return 0, 0, fmt.Errorf("opening an account: %w", err)
		}
		if err := queueSignUp(ctx, tx, account, now); err != nil {
			return 0, 0, err
		}
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO logins (account_id, provider, subject, username, display_name, email, created_at, signed_in_at, owns_expansion)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8) RETURNING login_id`,
		account, id.Provider, id.Subject, id.Username, id.DisplayName, contactEmail(id), now, id.OwnsExpansion).Scan(&login)
	if err != nil {
		return 0, 0, fmt.Errorf("recording a first sign-in: %w", err)
	}
	return login, account, nil
}

// canAddLogin returns ErrLoginTaken when id signs in to another account, or ErrHasLoginOfKind when account has
// another Discord, Microsoft or Google account. Adding id again to its own account is no error, and a new email address
// replaces the account's old one.
func canAddLogin(ctx context.Context, tx pgx.Tx, account int64, id Identity) error {
	var owner *int64
	var hasKind bool
	err := tx.QueryRow(ctx, `
		SELECT (SELECT account_id FROM logins WHERE provider = $2 AND subject = $3),
			EXISTS (SELECT FROM logins WHERE account_id = $1 AND provider = $2 AND subject <> $3 AND provider <> 'email')`,
		account, id.Provider, id.Subject).Scan(&owner, &hasKind)
	if err != nil {
		return fmt.Errorf("checking a way in to add: %w", err)
	}
	return loginRefusal(owner, account, hasKind)
}

// addLogin adds id to account at now as another way in, or for an email address in place of the account's old one,
// and returns the login; the caller links the account by it with autoLink once a session is started. It returns
// ErrLoginTaken or ErrHasLoginOfKind.
func addLogin(ctx context.Context, tx pgx.Tx, account int64, id Identity, now time.Time) (int64, error) {
	if _, err := tx.Exec(ctx, "SELECT FROM accounts WHERE account_id = $1 FOR UPDATE", account); err != nil {
		return 0, fmt.Errorf("reading an account: %w", err)
	}
	if err := canAddLogin(ctx, tx, account, id); err != nil {
		return 0, err
	}
	var login int64
	if id.Provider == "email" {
		err := tx.QueryRow(ctx, "UPDATE logins SET subject = $2, username = $2 WHERE account_id = $1 AND provider = 'email' RETURNING login_id",
			account, id.Subject).Scan(&login)
		if err == nil {
			return login, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("changing an email address: %w", err)
		}
	}
	err := tx.QueryRow(ctx, `
		INSERT INTO logins (account_id, provider, subject, username, display_name, email, created_at, signed_in_at, owns_expansion)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8)
		ON CONFLICT (provider, subject) DO UPDATE SET username = excluded.username, display_name = excluded.display_name, email = excluded.email,
			signed_in_at = excluded.signed_in_at, owns_expansion = excluded.owns_expansion
		RETURNING login_id`, account, id.Provider, id.Subject, id.Username, id.DisplayName, contactEmail(id), now, id.OwnsExpansion).Scan(&login)
	if err != nil {
		return 0, fmt.Errorf("adding a way in: %w", err)
	}
	return login, nil
}

// AddLogin adds the Discord, Microsoft, Google or CGE account id, at now, to the account whose session hashes to
// tokenHash. A CGE account links the account to the member its login names, even one an admin unlinked. It returns
// ErrNoSession, ErrLoginTaken, ErrHasLoginOfKind, or for a CGE account ErrNameLinked or ErrLinkedToOther.
func (s *PlayerStore) AddLogin(ctx context.Context, tokenHash []byte, id Identity, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var account int64
		err := tx.QueryRow(ctx, `
			SELECT l.account_id FROM player_sessions s JOIN logins l USING (login_id) WHERE s.token_hash = $1 AND s.expires_at > $2`,
			tokenHash, now).Scan(&account)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoSession
		}
		if err != nil {
			return fmt.Errorf("reading a session: %w", err)
		}
		if _, err := addLogin(ctx, tx, account, id, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT audit_own_login_added($1, $2, $3)", tokenHash, id.Provider, now); err != nil {
			return fmt.Errorf("auditing a way in added: %w", err)
		}
		return autoLink(ctx, tx, account, id, "", tokenHash, true, now)
	})
}

// RemoveOwnLogin removes the way in of kind provider from the account whose session hashes to tokenHash, at now.
// This browser's session moves to a way in that remains; others started by the removed one end. It returns
// ErrNoSession, ErrNoLogin when the account has no such way in, or ErrLastLogin for its only one.
func (s *PlayerStore) RemoveOwnLogin(ctx context.Context, tokenHash []byte, provider string, now time.Time) error {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT remove_own_login($1, $2, $3)", tokenHash, provider, now).Scan(&got); err != nil {
		return fmt.Errorf("removing a way in: %w", err)
	}
	return removeLoginResult(got)
}

// Session returns the account whose session hashes to tokenHash at now, renewing a session not renewed for a day.
// An unknown or ended session is ErrNoSession.
func (s *PlayerStore) Session(ctx context.Context, tokenHash []byte, now time.Time) (Account, error) {
	var l Account
	var expires time.Time
	var memberID *int64
	var member LinkedMember
	err := s.pool.QueryRow(ctx, `
		SELECT ac.account_id, l.login_id, l.provider, l.username, l.display_name, s.expires_at,
			m.member_id, coalesce(m.tta_name, ''), coalesce(p.name, ''), coalesce(p.player_id, 0),
			coalesce(CASE WHEN m.member_id IS NULL THEN ac.country_code ELSE m.country_code END, ''),
			CASE WHEN m.member_id IS NULL THEN coalesce(ac.zone, 'Unknown') ELSE m.zone END,
			coalesce(m.banned, false), coalesce(m.ban_reason, ''),
			coalesce(a.role, ''),
			(SELECT json_agg(json_build_object('provider', w.provider, 'username', w.username, 'display_name', w.display_name,
			                                   'email', CASE w.provider WHEN 'email' THEN w.subject ELSE w.email END,
			                                   'owns_expansion', w.owns_expansion) ORDER BY w.provider)
			 FROM logins w WHERE w.account_id = ac.account_id),
			coalesce(ac.news_seen_at, ac.created_at), ac.banner_dismissed,
			(SELECT count(*)::int FROM news n WHERE n.published_at <= $2 AND n.published_at > coalesce(ac.news_seen_at, ac.created_at)
				AND n.news_id IS DISTINCT FROM ac.banner_dismissed
				AND NOT EXISTS (SELECT 1 FROM news_dismissals d WHERE d.account_id = ac.account_id AND d.news_id = n.news_id)),
			ac.rating_decimals, ac.rating_delta, coalesce(ac.language, ''), ac.pulse_achievements_seen_at
		FROM player_sessions s
		JOIN logins l USING (login_id)
		JOIN accounts ac USING (account_id)
		LEFT JOIN members m ON m.member_id = ac.member_id
		LEFT JOIN players p ON p.player_id = m.player_id
		LEFT JOIN logins d ON d.account_id = ac.account_id AND d.provider = 'discord'
		LEFT JOIN admins a ON a.discord_id = d.subject
		WHERE s.token_hash = $1`, tokenHash, now).Scan(&l.ID, &l.LoginID, &l.Provider, &l.Username, &l.DisplayName, &expires,
		&memberID, &member.Name, &member.Player, &member.PlayerID, &l.Country, &l.Zone, &l.Banned, &l.BanReason,
		&l.AdminRole, &l.Logins,
		&l.NewsSeenAt, &l.DismissedBanner, &l.UnseenNews,
		&l.RatingDecimals, &l.RatingDelta, &l.Language, &l.PulseAchievementsSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNoSession
	}
	if err != nil {
		return Account{}, fmt.Errorf("reading a session: %w", err)
	}
	live, renew := sessionState(expires, now)
	if !live {
		return Account{}, ErrNoSession
	}
	if renew {
		if _, err := s.pool.Exec(ctx, "UPDATE player_sessions SET expires_at = $2 WHERE token_hash = $1", tokenHash, now.Add(SessionLife)); err != nil {
			return Account{}, fmt.Errorf("renewing a session: %w", err)
		}
	}
	if memberID != nil {
		member.ID = *memberID
		l.Member = &member
	}
	unseen, err := countUnseenMovies(ctx, s.pool, l.ID)
	if err != nil {
		return Account{}, err
	}
	l.UnseenMovies = unseen
	return l, nil
}

func countUnseenMovies(ctx context.Context, pool *pgxpool.Pool, account int64) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `
		SELECT count(*)::int
		FROM videos v
		JOIN accounts ac ON ac.account_id = $1
		WHERE coalesce(v.tta_override, v.is_tta) AND v.published_at > coalesce(ac.movies_seen_at, ac.created_at)`, account).Scan(&n)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "42P01" {
			return 0, nil
		}
		return 0, fmt.Errorf("counting unseen movies: %w", err)
	}
	return n, nil
}

// MarkMoviesSeen records now as the last time account visited the Movies feed.
func (s *PlayerStore) MarkMoviesSeen(ctx context.Context, account int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE accounts SET movies_seen_at = $2 WHERE account_id = $1", account, now)
	if err != nil {
		return fmt.Errorf("marking movies seen: %w", err)
	}
	return nil
}

// MarkPulseAchievementsSeen records now as the last time account viewed their Pulse achievements.
func (s *PlayerStore) MarkPulseAchievementsSeen(ctx context.Context, account int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE accounts SET pulse_achievements_seen_at = $2 WHERE account_id = $1", account, now)
	if err != nil {
		return fmt.Errorf("marking pulse achievements seen: %w", err)
	}
	return nil
}

// SignOut ends the session that hashes to tokenHash. One already ended is no error.
func (s *PlayerStore) SignOut(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, "DELETE FROM player_sessions WHERE token_hash = $1", tokenHash); err != nil {
		return fmt.Errorf("ending a session: %w", err)
	}
	return nil
}

// DeleteAccount deletes the account whose session hashes to tokenHash at now, with every login, session and
// request, clears its member's Discord name, country and zone, and audits it by the account's and member's ids alone.
// An unknown or ended session is ErrNoSession.
func (s *PlayerStore) DeleteAccount(ctx context.Context, tokenHash []byte, now time.Time) error {
	var deleted bool
	if err := s.pool.QueryRow(ctx, "SELECT delete_own_account($1, $2)", tokenHash, now).Scan(&deleted); err != nil {
		return fmt.Errorf("deleting a player's own account: %w", err)
	}
	if !deleted {
		return ErrNoSession
	}
	return nil
}

// checkSignUpName checks the TTA username an unlinked account's sign-up waits under: it returns ErrBadLinkName, or
// ErrNameLinked when the member the name names is linked to another account.
func checkSignUpName(ctx context.Context, tx pgx.Tx, account int64, name string) error {
	name, err := checkLinkName(name)
	if err != nil {
		return err
	}
	var elsewhere bool
	if err := tx.QueryRow(ctx, "SELECT name_linked_elsewhere($1, $2)", name, account).Scan(&elsewhere); err != nil {
		return fmt.Errorf("checking who holds a name: %w", err)
	}
	if elsewhere {
		return ErrNameLinked
	}
	return nil
}

// SetOwnDetails changes a player's own country and zone: their member's once linked, until then the account's,
// which a link moves to the member. nil leaves one as it is, and an empty country clears it. It returns ErrBadMember for
// a country that is not a known two-letter code or an empty zone. Whether the zone is a real one is the caller's to
// check.
func (s *PlayerStore) SetOwnDetails(ctx context.Context, account int64, country, zone *string) error {
	country, zone, err := cleanOwnDetails(country, zone)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE members SET country_code = CASE WHEN $2::text IS NULL THEN country_code ELSE nullif($2, '') END,
			zone = coalesce($3, zone)
		WHERE member_id = (SELECT member_id FROM accounts WHERE account_id = $1)`, account, country, zone)
	if err != nil {
		return fmt.Errorf("changing a member's own details: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE accounts SET country_code = CASE WHEN $2::text IS NULL THEN country_code ELSE nullif($2, '') END,
			zone = coalesce($3, zone)
		WHERE account_id = $1 AND member_id IS NULL`, account, country, zone); err != nil {
		return fmt.Errorf("keeping a player's own details: %w", err)
	}
	return nil
}

// DisplayPreferences are an account's settings for how the site shows it: rating decimals (0 or 1), the rating delta
// window, and the language. A nil field is left as it is.
type DisplayPreferences struct {
	Decimals *int
	Delta    *string
	Language *string
}

// SetDisplayPreferences saves an account's preferences p. Passing none, or a value the database's checks refuse,
// returns ErrBadPreference.
func (s *PlayerStore) SetDisplayPreferences(ctx context.Context, account int64, p DisplayPreferences) error {
	if p.Decimals == nil && p.Delta == nil && p.Language == nil {
		return ErrBadPreference
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE accounts
		SET rating_decimals = coalesce($2, rating_decimals),
		    rating_delta = coalesce($3, rating_delta),
		    language = coalesce($4, language)
		WHERE account_id = $1`, account, p.Decimals, p.Delta, p.Language)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" {
		return ErrBadPreference
	}
	if err != nil {
		return fmt.Errorf("saving display preferences: %w", err)
	}
	return nil
}

// moveAccountDetails gives an account's member the country and zone the player gave before the link, replacing the
// member's where one was given, and clears them from the account.
func moveAccountDetails(ctx context.Context, c conn, account int64) error {
	if _, err := c.Exec(ctx, `
		UPDATE members m SET country_code = coalesce(a.country_code, m.country_code), zone = coalesce(a.zone, m.zone)
		FROM accounts a
		WHERE a.account_id = $1 AND m.member_id = a.member_id AND (a.country_code IS NOT NULL OR a.zone IS NOT NULL)`, account); err != nil {
		return fmt.Errorf("moving a player's details to their member: %w", err)
	}
	if _, err := c.Exec(ctx, "UPDATE accounts SET country_code = NULL, zone = NULL WHERE account_id = $1 AND member_id IS NOT NULL", account); err != nil {
		return fmt.Errorf("clearing a linked account's details: %w", err)
	}
	return nil
}

// cgeLinkRefusal turns link_own_by_cge's answer into the error a player connecting a CGE account gets, or nil.
func cgeLinkRefusal(how string) error {
	switch how {
	case "name-linked":
		return ErrNameLinked
	case "other-member":
		return ErrLinkedToOther
	}
	return nil
}

// loginRefusal refuses adding a way in another account holds (owner, nil for none) or a second of a kind.
func loginRefusal(owner *int64, account int64, hasKind bool) error {
	switch {
	case owner != nil && *owner != account:
		return ErrLoginTaken
	case hasKind:
		return ErrHasLoginOfKind
	}
	return nil
}

// removeLoginResult turns remove_own_login's answer into nil or the error it means.
func removeLoginResult(got string) error {
	switch got {
	case "removed":
		return nil
	case "signed-out":
		return ErrNoSession
	case "none":
		return ErrNoLogin
	case "last":
		return ErrLastLogin
	}
	return fmt.Errorf("removing a way in: unexpected %q", got)
}

// sessionState reports whether a session expiring at expires is live at now, and whether it is due to be renewed:
// once it has less than SessionLife less sessionRenewal left.
func sessionState(expires, now time.Time) (live, renew bool) {
	if !now.Before(expires) {
		return false, false
	}
	return true, expires.Before(now.Add(SessionLife - sessionRenewal))
}

// checkLinkName returns a requested TTA username trimmed, or ErrBadLinkName for an empty one or one over 100
// characters.
func checkLinkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", ErrBadLinkName
	}
	return name, nil
}

// cleanOwnDetails returns a player's country as a code in capitals ("" clears it) and zone trimmed, nil for
// unchanged, or ErrBadMember for a country that is no code or an empty zone.
func cleanOwnDetails(country, zone *string) (*string, *string, error) {
	if country != nil {
		c := strings.ToUpper(strings.TrimSpace(*country))
		if c != "" && !countries[c] {
			return nil, nil, ErrBadMember
		}
		country = &c
	}
	if zone != nil {
		z := strings.TrimSpace(*zone)
		if z == "" {
			return nil, nil, ErrBadMember
		}
		zone = &z
	}
	return country, zone, nil
}
