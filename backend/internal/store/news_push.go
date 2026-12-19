// Push for site news: a member's choice to get news on their devices, their list of devices, and claiming each
// published item once for sending.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNoPushDevice means the member has no device with that id.
var ErrNoPushDevice = errors.New("no such device of yours")

// MyPushDevice is one of a member's devices as their list shows it; Endpoint stays in the api.
type MyPushDevice struct {
	ID       int64
	Endpoint string
	AddedAt  time.Time
}

// NewsPush is a news item due to be pushed.
type NewsPush struct {
	ID    int64
	Title string
	Body  string
	Link  *string
}

// MyNewsPush says whether the signed-in member gets news on their devices.
func (s *PlayerStore) MyNewsPush(ctx context.Context, sessionHash []byte, at time.Time) (bool, error) {
	var refusal *string
	var chosen bool
	if err := s.pool.QueryRow(ctx, `SELECT refusal, chosen FROM my_news_push($1, $2)`, sessionHash, at.UTC()).Scan(&refusal, &chosen); err != nil {
		return false, fmt.Errorf("my_news_push: %w", err)
	}
	if refusal != nil {
		return false, pulseRefusalError(*refusal)
	}
	return chosen, nil
}

// SetMyNewsPush turns news on the signed-in member's devices on or off.
func (s *PlayerStore) SetMyNewsPush(ctx context.Context, sessionHash []byte, wanted bool, at time.Time) error {
	var res string
	if err := s.pool.QueryRow(ctx, `SELECT set_my_news_push($1, $2, $3)`, sessionHash, at.UTC(), wanted).Scan(&res); err != nil {
		return fmt.Errorf("set_my_news_push: %w", err)
	}
	return pulseRefusalError(res)
}

// MyPushDevices lists the signed-in member's devices, newest first.
func (s *PlayerStore) MyPushDevices(ctx context.Context, sessionHash []byte, at time.Time) ([]MyPushDevice, error) {
	rows, err := s.pool.Query(ctx, `SELECT refusal, device, endpoint, added_at FROM my_push_devices($1, $2)`, sessionHash, at.UTC())
	if err != nil {
		return nil, fmt.Errorf("my_push_devices: %w", err)
	}
	defer rows.Close()
	var out []MyPushDevice
	for rows.Next() {
		var refusal *string
		var id *int64
		var endpoint *string
		var added *time.Time
		if err := rows.Scan(&refusal, &id, &endpoint, &added); err != nil {
			return nil, fmt.Errorf("reading a device: %w", err)
		}
		if refusal != nil {
			return nil, pulseRefusalError(*refusal)
		}
		out = append(out, MyPushDevice{ID: *id, Endpoint: *endpoint, AddedAt: *added})
	}
	return out, rows.Err()
}

// RemoveMyPushDevice removes one of the signed-in member's devices, or returns ErrNoPushDevice.
func (s *PlayerStore) RemoveMyPushDevice(ctx context.Context, sessionHash []byte, device int64, at time.Time) error {
	var res string
	if err := s.pool.QueryRow(ctx, `SELECT remove_my_push_device($1, $2, $3)`, sessionHash, at.UTC(), device).Scan(&res); err != nil {
		return fmt.Errorf("remove_my_push_device: %w", err)
	}
	if res == "no-device" {
		return ErrNoPushDevice
	}
	return pulseRefusalError(res)
}

// ClaimNewsPushes marks each item published by now and not yet pushed as pushed, once across every api, and
// returns them.
func (a *AdminStore) ClaimNewsPushes(ctx context.Context, now time.Time) ([]NewsPush, error) {
	rows, err := a.pool.Query(ctx, `
		UPDATE news SET pushed_at = $1
		WHERE pushed_at IS NULL AND published_at <= $1
		RETURNING news_id, title, body, link`, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("claiming news pushes: %w", err)
	}
	defer rows.Close()
	var pushes []NewsPush
	for rows.Next() {
		var p NewsPush
		if err := rows.Scan(&p.ID, &p.Title, &p.Body, &p.Link); err != nil {
			return nil, fmt.Errorf("reading a news push: %w", err)
		}
		pushes = append(pushes, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claiming news pushes: %w", err)
	}
	return pushes, nil
}

// NewsPushDevices lists the devices of every member who wants news and is not banned.
func (a *AdminStore) NewsPushDevices(ctx context.Context) ([]PushDevice, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT d.endpoint, d.p256dh, d.auth
		FROM push_subscriptions d
		JOIN news_push_members n USING (member_id)
		JOIN members m USING (member_id)
		WHERE NOT m.banned
		ORDER BY d.subscription_id`)
	if err != nil {
		return nil, fmt.Errorf("reading news push devices: %w", err)
	}
	defer rows.Close()
	var out []PushDevice
	for rows.Next() {
		var d PushDevice
		if err := rows.Scan(&d.Endpoint, &d.P256DH, &d.Auth); err != nil {
			return nil, fmt.Errorf("reading a news push device: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading news push devices: %w", err)
	}
	return out, nil
}
