// The notification outbox: new players, blitz reports and flags and the rest waiting to be posted, queued in
// the same transaction as what they tell of, and sent by admin's side, each once, with later tries after a failure.
package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/blitz"
)

// MaxNotificationAttempts is how many times a notification is tried before it is dropped.
const MaxNotificationAttempts = 10

// NotificationPutOff is how soon a notification put off is tried again.
const NotificationPutOff = time.Minute

// ErrPutOff, wrapped in a send's error, means the endpoint could not take the notification yet, such as Discord
// limiting the bot: it is tried again after NotificationPutOff without counting as a failed try.
var ErrPutOff = errors.New("put off")

// Notification is a notification as it is sent: its kind (sign_up, blitz_report and the rest) and
// what it tells of, read when it is sent.
type Notification struct {
	ID   int64
	Kind string
	// A first sign-in: how the account signs in (discord, email, …), and how it was linked (match, cge, approved or
	// "") with the member's name as Name.
	Name      string
	SignIns   []string
	LinkedHow string
	// A blitz result from CGE: the edition, round and players, and the result (a, b, draw or double_loss). A
	// withdrawal on the site from an edition linked to CGE (blitz_withdrawal): the edition, the player as Name, and
	// CGE's id for the tournament linked to it as CGETournament.
	Slug, Series, Edition string
	CGETournament         int
	Round                 int
	A, B, Result          string
	// Game is the game's number in a best-of-3 match, whose result is then that game's; 0 in a one-game match.
	// MatchID is the match of a blitz_thread (a game to make a private thread for) or blitz_deadline (one whose
	// deadline moved); RoundID the round of a blitz_replaced, published again without some games given threads, or of a
	// blitz_reminder.
	Game    int
	MatchID int64
	RoundID int64
	// An RSS item, posted to the endpoints taking FeedID. A feed failing or reading again: its kind (rss), its
	// name (its title or else its address), and FeedError, why it failed.
	FeedID             int64
	RSS                RSSNotice
	FeedKind, FeedName string
	FeedError          string
	// A Twitch or YouTube stream going live or ending: the stream, the twitch_streams or youtube_streams row it is
	// (StreamRef), and FeedID.
	StreamRef int64
	Twitch    TwitchNotice
	YouTube   YouTubeNotice
	// A community run published (ratings_run) or the changes in its top 10 (ratings_top10): the run, the one
	// current before it, and the counts. Top10 and Run.Link are filled in by the sender, which reads the boards.
	Run   RunNotice
	Top10 TopTenChange
	// A month's rating list first published (ratings_list): filled in by the sender likewise.
	List ListNews
	// A blitz round published (blitz_round), an edition finished (blitz_finished) or its sign-ups open
	// (blitz_sign_ups), in Slug, Series and Edition,
	// the round's number as Round: Blitz is filled in by the sender, which reads the edition as the site does. A
	// round's deadline coming (blitz_reminder) likewise, for the one endpoint ForEndpoint.
	Blitz       BlitzNews
	ForEndpoint int64
	// A game's thread (blitz_thread): its round's threads and the game, filled in by the sender likewise.
	Thread BlitzThreadNews
	// Feedback from a player, whose member's name is Name ("" while their account is not linked).
	Feedback FeedbackNotice
	// A blitz game that failed (blitz_game_failed), in Slug, Series, Edition, Round, A, B and Game: why, one of
	// BlitzFailures.
	Failure string
	// A Pulse pact report (pulse_pact_report).
	Pact PactNotice
}

// BlitzFailures are why a blitz game fails: not made on CGE within the start limit (late), refused by CGE, a player
// with no CGE account connected (no-cge), or made on CGE without its code kept (unrecorded).
var BlitzFailures = []string{"late", "refused", "no-cge", "unrecorded"}

// PactNotice is a Pulse pact report as it is posted: who reported it and the player they named ("" for none), the
// game's mode, name and CGE code ("" before it has one), and the reporter's note.
type PactNotice struct {
	Reporter, Accused, Mode, Game, Code, Note string
}

// FeedbackNotice is a player's feedback as it is posted: its kind (feedback or problem), the message, and the
// site's page it was sent from ("" for none).
type FeedbackNotice struct {
	Kind, Message, Page string
}

// BlitzThreadNews is a game's private thread as it is made: its round's threads, read for admin, and the game; for a
// reminder, the round's games by match instead.
type BlitzThreadNews struct {
	Threads blitz.Threads
	Game    blitz.ThreadGame
	ByMatch map[int64]blitz.ThreadGame
}

// BlitzNews is a blitz round's or edition's news as it is posted: the round's title, its games and byes, each
// player as Discord can name them, its deadline (nil while unset), whether the round was posted before with other
// games, the podium of a finished edition, the format and closing time (nil for none) of its open sign-ups, and the
// link to the edition's page.
type BlitzNews struct {
	Title string
	Games [][2]blitz.Person
	// ThirdPlace is the final round's third-place match, apart from its games; nil for none.
	ThirdPlace *[2]blitz.Person
	Byes       []blitz.Person
	// Choice is, in a stepladder's round that a seed chose their opponent for, whom they met and how; nil for none.
	Choice   *BlitzChoiceNews
	Deadline *time.Time
	Again    bool
	Podium   []BlitzPlace
	Format   BlitzFormat
	Closes   *time.Time
	Link     string
}

// BlitzChoiceNews is a stepladder seed's choice of opponent, by name: By met Opponent, whom they chose (Chose), or
// met by default as they did not choose.
type BlitzChoiceNews struct {
	By, Opponent string
	Chose        bool
}

// BlitzPlace is a place on a podium, 1 the top, and who shares it, each as Discord can name them.
type BlitzPlace struct {
	Place  int
	People []blitz.Person
}

// RunNotice is a published run's news: its id, the run current before it (0 for none), how many games it covers,
// and how many players have a better title than before (a first one included) and a worse one or none, by
// TitleOrder; both 0 without a run before. Link is the leaderboard's address.
type RunNotice struct {
	ID, BeforeID             int64
	Games                    int
	TitlesGained, TitlesLost int
	Link                     string
}

// ListNews is a monthly rating list as its news gives it: the month it is named for ("2027-01"), how its board
// moved, and what was won and played in the month it closes (Closed is that month's last day).
type ListNews struct {
	Month  string
	Closed time.Time
	ListMoves
	Champions      []MonthChampion
	Games, Players int
}

// ListMoves is how a month's board, as the site's leaderboard first shows it, moved from the month before: its ten
// best players, who left the top 10, who gained most in the top 100 (nil when nobody gained) and who is new there.
type ListMoves struct {
	Top, Out []ListPlace
	Climber  *ListPlace
	New      []ListPlace
}

// ListPlace is a player's place on a month's board (0 for one no longer on it), their place the month before (0 for
// one not on it then), and their conservative rating and its change. With no month before, Was is Place.
type ListPlace struct {
	Name             string
	Country          *string
	Place, Was       int
	CRating, Changed float64
}

// MonthChampion is who won a tournament's season in a month: a player, those sharing it, or a team's two under its
// name.
type MonthChampion struct {
	Tournament string
	Players    []string
	Team       string
}

// TopTenChange is how a top 10 changed: its new number one ("" when the same) and who came in and went out, in
// the new and old boards' order.
type TopTenChange struct {
	NumberOne string
	In, Out   []string
}

// TitleOrder is the titles from best to worst, as the engine ranks them.
var TitleOrder = []string{"WC", "SGM", "WCS", "WCB", "GM", "M", "P", "G", "S", "B", "W"}

// NotificationsSent counts what SendNotifications did: sent, failed (to be tried again), and given up on after
// MaxNotificationAttempts failures (counted as failed too).
type NotificationsSent struct {
	Sent, Failed, GaveUp int
}

// queueSignUp puts a sign_up notification in the outbox, due at now, about the new account.
func queueSignUp(ctx context.Context, tx pgx.Tx, account int64, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO notification_outbox (kind, account_id, created_at, next_at) VALUES ('sign_up', $1, $2, $2)`, account, now); err != nil {
		return fmt.Errorf("queueing a notification: %w", err)
	}
	return nil
}

// queueBlitzNotification puts a blitz_report notification in the outbox, due at now, about game
// number of match matchID.
func queueBlitzNotification(ctx context.Context, tx pgx.Tx, kind string, matchID int64, number int, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO notification_outbox (kind, match_id, game_number, created_at, next_at) VALUES ($1, $2, $3, $4, $4)`,
		kind, matchID, number, now); err != nil {
		return fmt.Errorf("queueing a notification: %w", err)
	}
	return nil
}

// delivery is how a post to an endpoint went: sent, or why not (an error that names no URL).
type delivery struct {
	endpoint int64
	err      error
}

// recordDeliveries keeps on each endpoint how its last post in deliveries went at now, endpoint by endpoint, each
// in its own statement: outside the sending transaction, so no endpoint is locked while Discord answers.
func (a *AdminStore) recordDeliveries(ctx context.Context, deliveries []delivery, now time.Time) error {
	slices.SortStableFunc(deliveries, func(x, y delivery) int { return cmp.Compare(x.endpoint, y.endpoint) })
	for _, d := range deliveries {
		var err error
		if d.err == nil {
			_, err = a.pool.Exec(ctx, "UPDATE notification_endpoints SET last_sent_at = $2, last_error = NULL, last_error_at = NULL WHERE endpoint_id = $1", d.endpoint, now)
		} else {
			_, err = a.pool.Exec(ctx, "UPDATE notification_endpoints SET last_error = $2, last_error_at = $3 WHERE endpoint_id = $1",
				d.endpoint, deliveryError(d.err), now)
		}
		if err != nil {
			return fmt.Errorf("recording how a notification went: %w", err)
		}
	}
	return nil
}

// forgetPostText clears an RSS item's text once its notification n, about ref, has left the outbox: what stays is
// its id and date, so it is never posted again.
func forgetPostText(ctx context.Context, tx pgx.Tx, n Notification, ref int64) error {
	if n.Kind != "rss_item" {
		return nil
	}
	if _, err := tx.Exec(ctx, "UPDATE rss_items SET title = '', url = '', summary = '', image_url = '' WHERE rss_item_id = $1", ref); err != nil {
		return fmt.Errorf("forgetting an item's text: %w", err)
	}
	return nil
}

// takes says whether e takes n: a game's thread or its notices when e takes blitz_threads, a Twitch or YouTube stream or an RSS item when e takes its feed and it passes e's
// options for it, a stream ended when e kept its post, a feed failing or reading again when e takes feed_failing,
// anything else when e takes its kind.
func (e NotificationEndpoint) takes(n Notification) bool {
	switch n.Kind {
	case "twitch_live":
		o, ok := e.options(n.FeedID)
		return ok && o.matches(n.Twitch)
	case "rss_item":
		o, ok := e.options(n.FeedID)
		return ok && o.matchesItem(n.RSS.Item)
	case "twitch_ended":
		_, ok := n.Twitch.Posts[e.ID]
		return ok
	case "youtube_live":
		o, ok := e.options(n.FeedID)
		return ok && o.matchesTitle(n.YouTube.Title)
	case "youtube_ended":
		_, ok := n.YouTube.Posts[e.ID]
		return ok
	case "feed_failed", "feed_recovered":
		return slices.Contains(e.Events, "feed_failing")
	case "blitz_reminder":
		return e.ID == n.ForEndpoint && slices.Contains(e.Events, n.Kind)
	case "blitz_thread", "blitz_deadline", "blitz_replaced":
		return slices.Contains(e.Events, "blitz_threads")
	}
	return slices.Contains(e.Events, n.Kind)
}

// notificationRetry is how long after its attempts-th failure a notification is tried again: a minute, doubling,
// at most an hour.
func notificationRetry(attempts int) time.Duration {
	return min(time.Minute<<(attempts-1), time.Hour)
}

// SendNotifications hands each of up to limit notifications due at now to send, in the order they were queued, once
// for each endpoint taking its kind, and deletes it once every one has it; one an endpoint failed is tried again
// later, for the endpoints that failed, or after NotificationPutOff, uncounted, when every failure was ErrPutOff. One
// no endpoint takes, whose request was answered, or whose report was removed or its flag resolved, or whose run was
// deleted, is dropped unsent. While another call is sending, it sends nothing, so they go out in turn.
func (a *AdminStore) SendNotifications(ctx context.Context, now time.Time, limit int,
	send func(context.Context, Notification, NotificationEndpoint) error) (NotificationsSent, error) {
	var done NotificationsSent
	var deliveries []delivery
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// One pass at a time, across the api's pods, so notifications go out in the order they were queued.
		var mine bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('notification_outbox'))").Scan(&mine); err != nil {
			return fmt.Errorf("taking the notifications' lock: %w", err)
		}
		if !mine {
			return nil
		}
		rows, err := tx.Query(ctx, "SELECT "+endpointColumns+" FROM notification_endpoints ORDER BY endpoint_id")
		if err != nil {
			return fmt.Errorf("reading the notification endpoints: %w", err)
		}
		endpoints, err := pgx.CollectRows(rows, scanEndpoint)
		if err != nil {
			return fmt.Errorf("reading the notification endpoints: %w", err)
		}
		rows, err = tx.Query(ctx, `
			SELECT o.notification_id, o.kind, coalesce(o.account_id, o.match_id, o.feed_id, o.twitch_stream_id, o.rss_item_id, o.youtube_stream_id, o.published_run_id, o.round_id, o.edition_id, o.feedback_id, o.pact_report_id, 0), o.attempts, o.sent_to,
			       CASE WHEN o.kind IN ('sign_up', 'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
			                            'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback',
			                            'pulse_pact_report', 'blitz_game_failed', 'blitz_withdrawal') THEN true
			            WHEN o.kind IN ('ratings_run', 'ratings_top10', 'ratings_list') THEN o.published_run_id IS NOT NULL
			            ELSE EXISTS (SELECT 1 FROM blitz_cge_games cg
			                 WHERE cg.match_id = bg.match_id AND cg.number = bg.number AND cg.state = 'finished') END,
			       coalesce(am.tta_name, fm.tta_name, wm.tta_name, ''),
			       coalesce((SELECT array_agg(DISTINCT l.provider ORDER BY l.provider) FROM logins l
			                 WHERE l.account_id = o.account_id), '{}'),
			       coalesce(ac.linked_how, ''),
			       coalesce(s.slug, ns.slug, ''), coalesce(s.name, ns.name, ''), coalesce(t.label, nt.label, ''), coalesce(r.number, nr.number, 0),
			       coalesce(ma.tta_name, ''), coalesce(mb.tta_name, ''),
			       coalesce(CASE WHEN bm.games > 1 THEN bg.result ELSE bm.result END, ''), CASE WHEN bm.games > 1 THEN coalesce(bg.number, o.game_number) ELSE 0 END,
			       coalesce(o.feed_id, ts.feed_id, ri.feed_id, ys.feed_id, 0), coalesce(ff.last_error, ''),
			       coalesce(o.twitch_stream_id, o.youtube_stream_id, 0), coalesce(tf.source, ''), coalesce(tf.display_name, ''), coalesce(ts.title, ''),
			       coalesce(ts.category, ''), coalesce(ts.thumbnail_url, ''), coalesce(ts.started_at, o.created_at), ts.ended_at,
			       coalesce((SELECT json_object_agg(tp.endpoint_id, json_build_object('message_id', tp.message_id, 'channel_id', tp.channel_id))
			                 FROM twitch_posts tp WHERE tp.twitch_stream_id = o.twitch_stream_id), '{}'),
			       coalesce(ff.kind, ''), coalesce(nullif(ff.display_name, ''), ff.source, ''),
			       coalesce(nullif(xf.display_name, ''), xf.source, ''), coalesce(ri.item_id, ''), coalesce(ri.title, ''), coalesce(ri.url, ''),
			       coalesce(ri.summary, ''), coalesce(ri.image_url, ''), coalesce(ri.published_at, o.created_at),
			       coalesce(vc.name, ''), coalesce(ys.video_id, ''), coalesce(ys.title, ''), coalesce(yv.thumbnail_url, ''),
			       coalesce(ys.started_at, o.created_at), ys.ended_at,
			       coalesce((SELECT json_object_agg(yp.endpoint_id, json_build_object('message_id', yp.message_id, 'channel_id', yp.channel_id))
			                 FROM youtube_posts yp WHERE yp.youtube_stream_id = o.youtube_stream_id), '{}'),
			       coalesce(o.published_run_id, 0), coalesce(o.before_run_id, 0), coalesce(rr.games, 0), coalesce(tc.gained, 0), coalesce(tc.lost, 0),
			       o.kind = 'blitz_round' AND EXISTS (SELECT 1 FROM blitz_round_posts bp WHERE bp.tournament_id = nr.tournament_id AND bp.number = nr.number),
			       coalesce(o.endpoint_id, 0), CASE WHEN o.kind IN ('blitz_thread', 'blitz_deadline') THEN o.match_id ELSE 0 END,
			       CASE WHEN o.kind IN ('blitz_replaced', 'blitz_reminder') THEN o.round_id ELSE 0 END,
			       coalesce(fb.kind, ''), coalesce(fb.message, ''), coalesce(fb.page, ''), coalesce(o.failure, ''),
			       coalesce(prr.name, ''), coalesce(pra.name, ''), coalesce(pm.mode, ''), coalesce(pm.game_name, ''), coalesce(pm.cge_game_code, ''), coalesce(pr.note, ''),
			       CASE WHEN o.kind = 'blitz_withdrawal' THEN coalesce(blitz_cge_tournament(o.edition_id), 0) ELSE 0 END
			FROM notification_outbox o
			LEFT JOIN members wm ON wm.member_id = o.member_id
			LEFT JOIN pulse_pact_reports pr ON pr.report_id = o.pact_report_id LEFT JOIN pulse_matches pm ON pm.match_id = pr.match_id
			LEFT JOIN players prr ON prr.player_id = pr.reporter_player_id LEFT JOIN players pra ON pra.player_id = pr.accused_player_id
			LEFT JOIN feedback fb ON fb.feedback_id = o.feedback_id
			LEFT JOIN accounts fa ON fa.account_id = fb.account_id LEFT JOIN members fm ON fm.member_id = fa.member_id
			LEFT JOIN blitz_rounds nr ON nr.round_id = o.round_id
			LEFT JOIN tournaments nt ON nt.tournament_id = coalesce(nr.tournament_id, o.edition_id)
			LEFT JOIN series ns ON ns.series_id = nt.series_id
			LEFT JOIN rating_runs rr ON rr.run_id = o.published_run_id
			LEFT JOIN LATERAL (
				SELECT count(*) FILTER (WHERE x.now < x.was) AS gained, count(*) FILTER (WHERE x.now > x.was) AS lost
				FROM (SELECT coalesce(array_position($3::text[], ta.title), 99) AS now, coalesce(array_position($3::text[], tb.title), 99) AS was, p.player_id
				      FROM (SELECT player_id, title FROM player_titles WHERE run_id = o.published_run_id) ta
				      FULL JOIN (SELECT player_id, title FROM player_titles WHERE run_id = o.before_run_id) tb USING (player_id)
				      JOIN players p USING (player_id)
				      WHERE `+notHiddenPlayer+`) x
			) tc ON o.kind = 'ratings_run' AND o.before_run_id IS NOT NULL
			LEFT JOIN youtube_streams ys ON ys.youtube_stream_id = o.youtube_stream_id LEFT JOIN videos yv ON yv.video_id = ys.video_id
			LEFT JOIN video_channels vc ON vc.channel_id = yv.channel_id
			LEFT JOIN rss_items ri ON ri.rss_item_id = o.rss_item_id LEFT JOIN feeds xf ON xf.feed_id = ri.feed_id
			LEFT JOIN twitch_streams ts ON ts.twitch_stream_id = o.twitch_stream_id LEFT JOIN feeds tf ON tf.feed_id = ts.feed_id
			LEFT JOIN feeds ff ON ff.feed_id = o.feed_id
			LEFT JOIN accounts ac ON ac.account_id = o.account_id LEFT JOIN members am ON am.member_id = ac.member_id
			LEFT JOIN blitz_matches bm ON bm.match_id = o.match_id
			LEFT JOIN blitz_match_games bg ON bg.match_id = bm.match_id AND bg.number = coalesce(o.game_number, 1)
			LEFT JOIN blitz_rounds r ON r.round_id = bm.round_id
			LEFT JOIN tournaments t ON t.tournament_id = r.tournament_id
			LEFT JOIN series s ON s.series_id = t.series_id
			LEFT JOIN blitz_entries xa ON xa.entry_id = bm.entry_a LEFT JOIN members ma ON ma.member_id = xa.member_id
			LEFT JOIN blitz_entries xb ON xb.entry_id = bm.entry_b LEFT JOIN members mb ON mb.member_id = xb.member_id
			WHERE o.next_at <= $1
			ORDER BY o.notification_id
			LIMIT $2
			FOR UPDATE OF o SKIP LOCKED`, now, limit, TitleOrder)
		if err != nil {
			return fmt.Errorf("reading the notifications due: %w", err)
		}
		type due struct {
			n        Notification
			ref      int64
			attempts int
			sentTo   []int64
			open     bool
		}
		var all []due
		for rows.Next() {
			var d due
			n := &d.n
			if err := rows.Scan(&n.ID, &n.Kind, &d.ref, &d.attempts, &d.sentTo, &d.open, &n.Name, &n.SignIns, &n.LinkedHow, &n.Slug, &n.Series,
				&n.Edition, &n.Round, &n.A, &n.B, &n.Result, &n.Game,
				&n.FeedID, &n.FeedError,
				&n.StreamRef, &n.Twitch.Login, &n.Twitch.DisplayName, &n.Twitch.Title, &n.Twitch.Category, &n.Twitch.ThumbnailURL,
				&n.Twitch.StartedAt, &n.Twitch.EndedAt, &n.Twitch.Posts, &n.FeedKind, &n.FeedName,
				&n.RSS.Feed, &n.RSS.Item.ItemID, &n.RSS.Item.Title, &n.RSS.Item.URL, &n.RSS.Item.Summary, &n.RSS.Item.ImageURL,
				&n.RSS.Item.PublishedAt,
				&n.YouTube.Channel, &n.YouTube.VideoID, &n.YouTube.Title, &n.YouTube.ThumbnailURL, &n.YouTube.StartedAt, &n.YouTube.EndedAt,
				&n.YouTube.Posts,
				&n.Run.ID, &n.Run.BeforeID, &n.Run.Games, &n.Run.TitlesGained, &n.Run.TitlesLost, &n.Blitz.Again, &n.ForEndpoint, &n.MatchID, &n.RoundID,
				&n.Feedback.Kind, &n.Feedback.Message, &n.Feedback.Page, &n.Failure,
				&n.Pact.Reporter, &n.Pact.Accused, &n.Pact.Mode, &n.Pact.Game, &n.Pact.Code, &n.Pact.Note, &n.CGETournament); err != nil {
				rows.Close()
				return fmt.Errorf("reading a notification: %w", err)
			}
			all = append(all, d)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("reading the notifications due: %w", err)
		}
		// A repeat of a notification in this batch tells nothing more, being read from the same data.
		seen := map[string]bool{}
		for _, d := range all {
			key := dueKey(d.n, d.ref)
			if seen[key] {
				if _, err := tx.Exec(ctx, "DELETE FROM notification_outbox WHERE notification_id = $1", d.n.ID); err != nil {
					return fmt.Errorf("deleting a repeated notification: %w", err)
				}
				continue
			}
			seen[key] = true
			var pass []delivery
			var failed, putOff bool
			d.sentTo, pass, failed, putOff = deliver(ctx, d.n, d.open, d.sentTo, endpoints, send)
			deliveries = append(deliveries, pass...)
			attempts := d.attempts + 1
			tallyPass(&done, failed, putOff, d.open, len(d.sentTo), attempts)
			fate := fateOf(failed, putOff, attempts)
			if fate == fatePutOff {
				if _, err := tx.Exec(ctx, "UPDATE notification_outbox SET next_at = $2, sent_to = $3 WHERE notification_id = $1",
					d.n.ID, now.Add(NotificationPutOff), d.sentTo); err != nil {
					return fmt.Errorf("putting a notification off: %w", err)
				}
				continue
			}
			if fate == fateDone {
				if !failed && d.open && d.n.Kind == "blitz_round" && len(d.sentTo) > 0 {
					if err := keepRoundPost(ctx, tx, d.n.ID); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, "DELETE FROM notification_outbox WHERE notification_id = $1", d.n.ID); err != nil {
					return fmt.Errorf("deleting a notification: %w", err)
				}
				if err := forgetPostText(ctx, tx, d.n, d.ref); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, "UPDATE notification_outbox SET attempts = $2, next_at = $3, sent_to = $4 WHERE notification_id = $1",
				d.n.ID, attempts, now.Add(notificationRetry(attempts)), d.sentTo); err != nil {
				return fmt.Errorf("putting a notification off: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return NotificationsSent{}, err
	}
	return done, a.recordDeliveries(ctx, deliveries, now)
}

// dueKey tells a notification from its twins: the same kind, about the same thing, for the same endpoint; a failed
// blitz game by its game and why too.
func dueKey(n Notification, ref int64) string {
	if n.Kind == "blitz_game_failed" {
		return fmt.Sprint(n.Kind, ref, n.Game, n.Failure)
	}
	return fmt.Sprint(n.Kind, ref, n.ForEndpoint)
}

// deliver sends n, while open, to each endpoint not paused that takes it and is not in sentTo. It returns sentTo
// with the endpoints it reached, each delivery, whether any failed, and whether every failure was ErrPutOff.
func deliver(ctx context.Context, n Notification, open bool, sentTo []int64, endpoints []NotificationEndpoint,
	send func(context.Context, Notification, NotificationEndpoint) error) ([]int64, []delivery, bool, bool) {
	var deliveries []delivery
	failed, putOff := false, true
	for _, e := range endpoints {
		if !open || e.Paused || !e.takes(n) || slices.Contains(sentTo, e.ID) {
			continue
		}
		sendErr := send(ctx, n, e)
		deliveries = append(deliveries, delivery{e.ID, sendErr})
		if sendErr != nil {
			failed = true
			putOff = putOff && errors.Is(sendErr, ErrPutOff)
			continue
		}
		sentTo = append(sentTo, e.ID)
	}
	return sentTo, deliveries, failed, putOff
}

// dueFate is what becomes of a notification after a pass.
type dueFate int

const (
	// fatePutOff tries it again after NotificationPutOff, its attempts unchanged.
	fatePutOff dueFate = iota
	// fateRetry tries it again after notificationRetry.
	fateRetry
	// fateDone takes it out of the outbox: sent, or given up.
	fateDone
)

// fateOf decides a notification's fate after attempt attempts: put off when every failure was, done when nothing
// failed or it has run out of attempts, else tried again.
func fateOf(failed, putOff bool, attempts int) dueFate {
	switch {
	case failed && putOff:
		return fatePutOff
	case !failed || attempts >= MaxNotificationAttempts:
		return fateDone
	}
	return fateRetry
}

// tallyPass counts a pass in done: a failure, a notification sent (open, to at least one endpoint), or given up (a
// failure, not put off, on its last attempt).
func tallyPass(done *NotificationsSent, failed, putOff, open bool, sent, attempts int) {
	switch {
	case failed:
		done.Failed++
	case open && sent > 0:
		done.Sent++
	}
	if failed && !putOff && attempts >= MaxNotificationAttempts {
		done.GaveUp++
	}
}

// deliveryError is a failed delivery's error as an endpoint keeps it, cut to maxFeedError characters.
func deliveryError(err error) string {
	msg := []rune(err.Error())
	return string(msg[:min(len(msg), maxFeedError)])
}
