//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var feedbackAt = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

// feedbackSender is a signed-in account, linked to a new member named name unless name is "", and its session's
// token hash, valid at feedbackAt.
func feedbackSender(t *testing.T, pool *pgxpool.Pool, name string) []byte {
	t.Helper()
	token := tokenHash(t.Name() + snowflake())
	if _, err := pool.Exec(context.Background(), `
		WITH m AS (INSERT INTO members (tta_name) SELECT $1 WHERE $1 <> '' RETURNING member_id),
		a AS (INSERT INTO accounts (created_at, member_id, linked_how, linked_at)
		      SELECT $3, m.member_id, CASE WHEN m.member_id IS NULL THEN NULL ELSE 'approved' END,
		             CASE WHEN m.member_id IS NULL THEN NULL ELSE $3::timestamptz END
		      FROM (SELECT 1) one LEFT JOIN m ON true RETURNING account_id),
		l AS (INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
		      SELECT 'discord', $2, 'player', $3, $3, account_id FROM a RETURNING login_id)
		INSERT INTO player_sessions (token_hash, login_id, created_at, expires_at)
		SELECT $4, login_id, $3, $3::timestamptz + interval '1 day' FROM l`,
		name, snowflake(), feedbackAt.Add(-time.Hour), token); err != nil {
		t.Fatalf("signing in a feedback sender: %v", err)
	}
	return token
}

// feedbackFrom is the ids of the feedback the session's account sent, oldest first.
func feedbackFrom(t *testing.T, pool *pgxpool.Pool, session []byte) []int64 {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT f.feedback_id FROM feedback f
		JOIN logins l ON l.account_id = f.account_id JOIN player_sessions s ON s.login_id = l.login_id
		WHERE s.token_hash = $1 ORDER BY f.feedback_id`, session)
	if err != nil {
		t.Fatalf("reading feedback: %v", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("reading feedback: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestSendingFeedbackRefusesWhatTheTableWouldNot(t *testing.T) {
	pool := shared(t)
	p := NewPlayerStore(asPlayerLogin(t, pool))
	b := build(pool, "feedback")
	tests := []struct {
		name          string
		session       []byte
		at            time.Time
		kind, message string
		page          string
		want          error
	}{
		{"signed out", tokenHash("no such session" + snowflake()), feedbackAt, "feedback", "Hello", "/", ErrNoSession},
		{"a session expired", feedbackSender(t, pool, b.n("Ann")), feedbackAt.Add(48 * time.Hour), "feedback", "Hello", "/", ErrNoSession},
		{"an empty message", feedbackSender(t, pool, b.n("Bob")), feedbackAt, "problem", "  \n ", "/", ErrFeedbackEmpty},
		{"a message too long", feedbackSender(t, pool, b.n("Cy")), feedbackAt, "feedback", strings.Repeat("a", 2001), "/", ErrFeedbackTooLong},
		{"a kind not offered", feedbackSender(t, pool, b.n("Di")), feedbackAt, "praise", "Hello", "/", ErrBadFeedback},
		{"a page not on the site", feedbackSender(t, pool, b.n("Ed")), feedbackAt, "feedback", "Hello", "https://example.com/", ErrBadFeedback},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := p.SendFeedback(context.Background(), tt.session, tt.kind, tt.message, tt.page, tt.at)
			if !errors.Is(err, tt.want) {
				t.Errorf("SendFeedback = %v, want %v", err, tt.want)
			}
			if got := feedbackFrom(t, pool, tt.session); len(got) != 0 {
				t.Errorf("feedback kept = %v, want none", got)
			}
		})
	}
}

func TestAPlayerHasAtMostThreeFeedbackOpenAtOnce(t *testing.T) {
	pool := shared(t)
	p, a := NewPlayerStore(asPlayerLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	session := feedbackSender(t, pool, build(pool, "feedback").n("Ann"))
	for i := range 3 {
		if err := p.SendFeedback(ctx, session, "feedback", "Idea", "/", feedbackAt); err != nil {
			t.Fatalf("SendFeedback #%d: %v", i+1, err)
		}
	}
	if err := p.SendFeedback(ctx, session, "feedback", "Idea", "/", feedbackAt); !errors.Is(err, ErrFeedbackTooMany) {
		t.Errorf("a fourth open = %v, want ErrFeedbackTooMany", err)
	}
	if err := a.ResolveFeedback(ctx, feedbackFrom(t, pool, session)[0], "backlogged", "", feedbackAt); err != nil {
		t.Fatalf("ResolveFeedback: %v", err)
	}
	if err := p.SendFeedback(ctx, session, "feedback", "Idea", "/", feedbackAt); err != nil {
		t.Errorf("after one is backlogged, SendFeedback = %v, want it kept", err)
	}
}

func TestSentFeedbackIsPostedOnceToTheWebhooksTakingItNamingThePlayer(t *testing.T) {
	pool := alone(t) // sending reads every notification due
	p, a := NewPlayerStore(asPlayerLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	takes := endpoint(t, a, "Feedback", 1, "feedback")
	endpoint(t, a, "Sign-ups", 2, "sign_up")
	session := feedbackSender(t, pool, "Ann")
	if err := p.SendFeedback(ctx, session, "problem", "  The board is blank  ", "/ratings/", feedbackAt); err != nil {
		t.Fatalf("SendFeedback: %v", err)
	}
	var got []string
	send := func(_ context.Context, n Notification, e NotificationEndpoint) error {
		got = append(got, fmt.Sprintf("%d %s %s %s %q %s", e.ID, n.Kind, n.Name, n.Feedback.Kind, n.Feedback.Message, n.Feedback.Page))
		return nil
	}
	for range 2 {
		if _, err := a.SendNotifications(ctx, feedbackAt, 10, send); err != nil {
			t.Fatalf("SendNotifications: %v", err)
		}
	}
	want := []string{fmt.Sprintf("%d feedback Ann problem %q /ratings/", takes, "The board is blank")}
	if !slices.Equal(got, want) {
		t.Errorf("sent = %q, want %q", got, want)
	}
}

func TestAdminListsFeedbackOpenFirstAndMayChangeARuling(t *testing.T) {
	pool := shared(t)
	p, a := NewPlayerStore(asPlayerLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	b := build(pool, "feedback")
	ann, unlinked := feedbackSender(t, pool, b.n("Ann")), feedbackSender(t, pool, "")
	for _, s := range []struct {
		session []byte
		message string
	}{{ann, b.n("first")}, {unlinked, b.n("second")}, {ann, b.n("third")}} {
		if err := p.SendFeedback(ctx, s.session, "feedback", s.message, "/", feedbackAt); err != nil {
			t.Fatalf("SendFeedback(%s): %v", s.message, err)
		}
	}
	first := feedbackFrom(t, pool, ann)[0]
	if err := a.ResolveFeedback(ctx, first, "backlogged", "Later", feedbackAt.Add(time.Hour)); err != nil {
		t.Fatalf("ResolveFeedback(backlogged): %v", err)
	}
	if err := a.ResolveFeedback(ctx, first, "actioned", "Fixed in the menu", feedbackAt.Add(2*time.Hour)); err != nil {
		t.Errorf("changing the ruling = %v, want it kept", err)
	}
	if err := a.ResolveFeedback(ctx, first, "open", "", feedbackAt); !errors.Is(err, ErrBadFeedback) {
		t.Errorf("ruling open = %v, want ErrBadFeedback", err)
	}
	if err := a.ResolveFeedback(ctx, -1, "denied", "", feedbackAt); !errors.Is(err, ErrNoFeedback) {
		t.Errorf("ruling on none = %v, want ErrNoFeedback", err)
	}
	items, err := a.Feedback(ctx)
	if err != nil {
		t.Fatalf("Feedback: %v", err)
	}
	mine := append(feedbackFrom(t, pool, ann), feedbackFrom(t, pool, unlinked)...)
	var got []string
	for _, f := range items {
		if slices.Contains(mine, f.ID) {
			got = append(got, fmt.Sprintf("%s %s %s %s", b.plain(f.Message), b.plain(f.Name), f.State, f.Note))
		}
	}
	want := []string{"third Ann open ", "second  open ", "first Ann actioned Fixed in the menu"}
	if !slices.Equal(got, want) {
		t.Errorf("Feedback = %q, want %q", got, want)
	}
}

func TestAnAdminDeletesFeedback(t *testing.T) {
	pool := shared(t)
	p, a := NewPlayerStore(asPlayerLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	session := feedbackSender(t, pool, build(pool, "feedback").n("Ann"))
	if err := p.SendFeedback(ctx, session, "problem", "Spam", "/", feedbackAt); err != nil {
		t.Fatalf("SendFeedback: %v", err)
	}
	id := feedbackFrom(t, pool, session)[0]
	if err := a.DeleteFeedback(ctx, id); err != nil {
		t.Fatalf("DeleteFeedback: %v", err)
	}
	if got := feedbackFrom(t, pool, session); len(got) != 0 {
		t.Errorf("after deleting, feedback = %v, want none", got)
	}
	if err := a.DeleteFeedback(ctx, id); !errors.Is(err, ErrNoFeedback) {
		t.Errorf("deleting again = %v, want ErrNoFeedback", err)
	}
}

func TestAPlayerReadsTheirOwnFeedbackNewestFirstWithTheTeamsNote(t *testing.T) {
	pool := shared(t)
	p, a := NewPlayerStore(asPlayerLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	b := build(pool, "feedback")
	mine, other := feedbackSender(t, pool, b.n("Ann")), feedbackSender(t, pool, b.n("Bob"))
	for _, f := range []struct {
		session []byte
		message string
	}{{mine, "Blank board"}, {other, "Not Ann's"}, {mine, "Nice menu"}} {
		if err := p.SendFeedback(ctx, f.session, "feedback", f.message, "/", feedbackAt); err != nil {
			t.Fatalf("SendFeedback(%s): %v", f.message, err)
		}
	}
	if err := a.ResolveFeedback(ctx, feedbackFrom(t, pool, mine)[0], "denied", "Works for us", feedbackAt.Add(time.Hour)); err != nil {
		t.Fatalf("ResolveFeedback: %v", err)
	}
	got, err := p.OwnFeedback(ctx, mine, feedbackAt.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("OwnFeedback: %v", err)
	}
	var shown []string
	for _, f := range got {
		shown = append(shown, f.Message+" "+f.State+" "+f.Note)
	}
	if want := []string{"Nice menu open ", "Blank board denied Works for us"}; !slices.Equal(shown, want) {
		t.Errorf("OwnFeedback = %q, want %q", shown, want)
	}
}
