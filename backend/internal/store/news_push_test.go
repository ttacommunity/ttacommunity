//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestOnlyMembersWhoChoseNewsGetItOnTheirDevices(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	devices := map[string]string{}
	for _, m := range []struct {
		name          string
		chose, banned bool
	}{{"ann", true, false}, {"benny", false, false}, {"cy", true, true}} {
		member, session := pulseMember(t, a, p, b, m.name)
		devices[m.name] = "https://push.example/" + b.n(m.name)
		if err := p.SavePushSubscription(ctx, session, devices[m.name], "key", "auth", signInAt); err != nil {
			t.Fatalf("saving %s's device: %v", m.name, err)
		}
		if err := p.SetMyNewsPush(ctx, session, m.chose, signInAt); err != nil {
			t.Fatalf("setting %s's news: %v", m.name, err)
		}
		if m.banned {
			exec(t, pool, "a ban", "UPDATE members SET banned = true, banned_at = now() WHERE member_id = $1", member)
		}
	}

	got, err := a.NewsPushDevices(ctx)
	if err != nil {
		t.Fatalf("NewsPushDevices: %v", err)
	}
	pushedTo := map[string]bool{}
	for _, d := range got {
		pushedTo[d.Endpoint] = true
	}
	if !pushedTo[devices["ann"]] || pushedTo[devices["benny"]] || pushedTo[devices["cy"]] {
		t.Errorf("news goes to ann %v, benny %v, cy %v; want ann, who chose it, not benny, who did not, nor cy, who is banned",
			pushedTo[devices["ann"]], pushedTo[devices["benny"]], pushedTo[devices["cy"]])
	}
}

func TestTwoClaimsAtOnceTakeANewsItemOnce(t *testing.T) {
	alone(t) // a claim takes every unpushed item
	_, a, _, b := playersFixture(t)
	ctx := context.Background()
	at := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	item := addNews(t, a, newsAt(b.n("once"), "site", at))[0]

	results := make(chan []NewsPush, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			got, err := a.ClaimNewsPushes(ctx, at)
			results <- got
			errs <- err
		}()
	}
	claimed := 0
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("ClaimNewsPushes: %v", err)
		}
		for _, n := range <-results {
			if n.ID == item {
				claimed++
			}
		}
	}
	if claimed != 1 {
		t.Errorf("the item was claimed %d times by two claims at once, want once", claimed)
	}
}

func TestANewsItemIsPushedWhenItsTimeComes(t *testing.T) {
	alone(t) // a claim takes every unpushed item
	_, a, _, b := playersFixture(t)
	ctx := context.Background()
	at := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	item := addNews(t, a, newsAt(b.n("later"), "site", at))[0]
	has := func(ns []NewsPush) bool {
		return slices.ContainsFunc(ns, func(n NewsPush) bool { return n.ID == item })
	}

	before, err := a.ClaimNewsPushes(ctx, at.Add(-time.Minute))
	if err != nil {
		t.Fatalf("ClaimNewsPushes before: %v", err)
	}
	when, err := a.ClaimNewsPushes(ctx, at)
	if err != nil {
		t.Fatalf("ClaimNewsPushes at: %v", err)
	}
	if has(before) || !has(when) {
		t.Errorf("claimed a minute before = %v, at its time = %v; want only at its time", has(before), has(when))
	}
}

func TestAMemberSeesAndRemovesOnlyTheirOwnDevices(t *testing.T) {
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	_, ann := pulseMember(t, a, p, b, "ann")
	_, ben := pulseMember(t, a, p, b, "benny")
	for i, d := range []struct {
		session []byte
		name    string
	}{{ann, "ann-1"}, {ann, "ann-2"}, {ben, "benny-1"}} {
		if err := p.SavePushSubscription(ctx, d.session, "https://push.example/"+b.n(d.name), "key", "auth", signInAt.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("saving %s: %v", d.name, err)
		}
	}
	endpoints := func(session []byte) ([]string, []int64) {
		t.Helper()
		ds, err := p.MyPushDevices(ctx, session, signInAt)
		if err != nil {
			t.Fatalf("MyPushDevices: %v", err)
		}
		var es []string
		var ids []int64
		for _, d := range ds {
			es = append(es, d.Endpoint)
			ids = append(ids, d.ID)
		}
		return es, ids
	}

	annHas, annIDs := endpoints(ann)
	if want := []string{"https://push.example/" + b.n("ann-2"), "https://push.example/" + b.n("ann-1")}; !slices.Equal(annHas, want) {
		t.Errorf("ann's devices = %v, want her own, newest first, %v", annHas, want)
	}
	_, benIDs := endpoints(ben)
	if err := p.RemoveMyPushDevice(ctx, ann, benIDs[0], signInAt); !errors.Is(err, ErrNoPushDevice) {
		t.Errorf("ann removing benny's device: err = %v, want ErrNoPushDevice", err)
	}
	if err := p.RemoveMyPushDevice(ctx, ann, annIDs[0], signInAt); err != nil {
		t.Fatalf("ann removing her own device: %v", err)
	}
	if annHas, _ := endpoints(ann); len(annHas) != 1 {
		t.Errorf("ann's devices after removing one = %v, want one left", annHas)
	}
	if benHas, _ := endpoints(ben); len(benHas) != 1 {
		t.Errorf("benny's devices after ann's attempt = %v, want his one", benHas)
	}
}

func TestAMemberTurnsNewsOnTheirDevicesOnAndOff(t *testing.T) {
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	_, session := pulseMember(t, a, p, b, "ann")
	for _, want := range []bool{true, true, false} {
		if err := p.SetMyNewsPush(ctx, session, want, signInAt); err != nil {
			t.Fatalf("SetMyNewsPush(%v): %v", want, err)
		}
		if got, err := p.MyNewsPush(ctx, session, signInAt); err != nil || got != want {
			t.Errorf("MyNewsPush after setting %v = %v, %v; want %v", want, got, err, want)
		}
	}
}

func TestNewsPushRefusesASignedOutPlayer(t *testing.T) {
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	none := []byte(fmt.Sprintf("no-session-%s", b.n("x")))
	if err := p.SetMyNewsPush(ctx, none, true, signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("SetMyNewsPush signed out: err = %v, want ErrNoSession", err)
	}
	if _, err := p.MyPushDevices(ctx, none, signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("MyPushDevices signed out: err = %v, want ErrNoSession", err)
	}
	if err := p.RemoveMyPushDevice(ctx, none, 1, signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("RemoveMyPushDevice signed out: err = %v, want ErrNoSession", err)
	}
}
