//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	"ttacommunity/backend/internal/features"
)

func TestTheSiteReadsAFeaturesSettingAsAdminLastSetIt(t *testing.T) {
	pool := shared(t)
	a := NewAdminStore(asAdminLogin(t, pool))
	r := NewRatingsReader(asReader(t, pool))
	ctx := context.Background()
	at := time.Date(2031, 2, 1, 9, 0, 0, 0, time.UTC)
	for i, s := range []features.Setting{features.Admins, features.On, features.Off} {
		when := at.AddDate(0, 0, i)
		if err := a.SetFeature(ctx, "invented-atlas", s, when); err != nil {
			t.Fatalf("SetFeature(%s): %v", s, err)
		}
		settings, err := r.FeatureSettings(ctx)
		if err != nil {
			t.Fatalf("FeatureSettings: %v", err)
		}
		if got := settings["invented-atlas"]; got.Setting != s || !got.ChangedAt.Equal(when) {
			t.Errorf("got = %+v, want %s set at %s", got, s, when)
		}
	}
}
