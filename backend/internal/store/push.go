// The site's push notifications: a member's registered devices.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrPushOff, ErrPushNotYours and ErrPushTestCooldown are why a test push was not sent: push is not set up here, no
// device of the member's is at the endpoint, or this device had a test less than a cooldown ago.
var (
	ErrPushOff          = errors.New("push notifications are not set up here")
	ErrPushNotYours     = errors.New("this device is not registered for your notifications; turn them on again")
	ErrPushTestCooldown = errors.New("a test was sent to this device moments ago; wait a little and try again")
)

// PushDevice is a device registered for push: where to send, and the keys to encrypt for it.
type PushDevice struct {
	Endpoint, P256DH, Auth string
}

// SavePushSubscription stores or updates a browser Web Push subscription for the signed-in player.
func (s *PlayerStore) SavePushSubscription(ctx context.Context, sessionHash []byte, endpoint, p256dh, auth string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT save_push_subscription($1, $2, $3, $4, $5)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint), strings.TrimSpace(p256dh), strings.TrimSpace(auth),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("save_push_subscription: %w", err)
	}
	if res == "bad-endpoint" || res == "bad-keys" {
		return ErrPulseBadPush
	}
	return pulseRefusalError(res)
}

// DeletePushSubscription removes the signed-in player's Web Push subscription at endpoint, or returns
// ErrPulseBadPush when none is named.
func (s *PlayerStore) DeletePushSubscription(ctx context.Context, sessionHash []byte, endpoint string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT delete_push_subscription($1, $2, $3)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("delete_push_subscription: %w", err)
	}
	if res == "bad-endpoint" {
		return ErrPulseBadPush
	}
	return pulseRefusalError(res)
}

// MyPushDevice returns the signed-in member's device registered at endpoint, and false when it is not theirs or none is.
func (s *PlayerStore) MyPushDevice(ctx context.Context, sessionHash []byte, endpoint string, at time.Time) (PushDevice, bool, error) {
	d := PushDevice{Endpoint: endpoint}
	err := s.pool.QueryRow(ctx, `SELECT p256dh, auth FROM push_device_of($1, $2, $3)`, sessionHash, at.UTC(), endpoint).Scan(&d.P256DH, &d.Auth)
	if errors.Is(err, pgx.ErrNoRows) {
		return PushDevice{}, false, nil
	}
	if err != nil {
		return PushDevice{}, false, fmt.Errorf("push_device_of: %w", err)
	}
	return d, true, nil
}
