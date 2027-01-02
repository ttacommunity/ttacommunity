package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/store"
)

// stubHolders answers Everyone with people or err.
type stubHolders struct {
	people []adminroles.Person
	err    error
}

func (s stubHolders) Everyone(context.Context) ([]adminroles.Person, error) { return s.people, s.err }

// stubFollower records each list of people it is told to follow.
type stubFollower struct{ followed [][]store.Admin }

func (s *stubFollower) FollowRoles(_ context.Context, people []store.Admin) error {
	s.followed = append(s.followed, people)
	return nil
}

func TestFollowRolesRecordsWhatDiscordSays(t *testing.T) {
	holders := stubHolders{people: []adminroles.Person{
		{DiscordID: "100000000000000001", Name: "Admin One", Role: "admin"},
		{DiscordID: "100000000000000002", Name: "Tester Two", Role: "tester"},
	}}
	admins := &stubFollower{}
	followRolesOnce(context.Background(), holders, admins, slog.New(slog.DiscardHandler))
	want := []store.Admin{
		{DiscordID: "100000000000000001", Name: "Admin One", Role: "admin"},
		{DiscordID: "100000000000000002", Name: "Tester Two", Role: "tester"},
	}
	if len(admins.followed) != 1 || !slices.Equal(admins.followed[0], want) {
		t.Errorf("followed = %+v, want once %+v", admins.followed, want)
	}
}

func TestFollowRolesKeepsTheLastAnswerWhenDiscordFails(t *testing.T) {
	var logged bytes.Buffer
	admins := &stubFollower{}
	followRolesOnce(context.Background(), stubHolders{err: errors.New("calling Discord: HTTP 503")}, admins, slog.New(slog.NewJSONHandler(&logged, nil)))
	if len(admins.followed) != 0 {
		t.Errorf("followed = %+v, want nothing: the table keeps Discord's last answer", admins.followed)
	}
	if !strings.Contains(logged.String(), `"level":"ERROR"`) {
		t.Errorf("logged %q, want an error", logged.String())
	}
}
