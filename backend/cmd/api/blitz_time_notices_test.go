package main

import (
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// aProposal is Ann's proposal to a player in Paris who reads French, for 17:00 UTC on 2 January 2027.
func aProposal() store.BlitzTimeNotice {
	return store.BlitzTimeNotice{MatchID: 7, Slug: "cup", Name: "Blitz Cup", Edition: "2027", Round: 3, From: "Ann_*1*",
		StartsAt: time.Date(2027, 1, 2, 17, 0, 0, 0, time.UTC), Message: "Evening? **ok**", Language: "fr", Zone: "Europe/Paris",
		Email: "bob@example.test", Unsubscribe: "00000000-0000-4000-8000-000000000001"}
}

func TestATimeNoticeIsWrittenInThePlayersLanguageAndZone(t *testing.T) {
	got := blitzTimeTexts(aProposal(), "https://site.test", "https://api.test")
	for _, tc := range []struct{ what, text, want string }{
		{"the subject", got.mail.Subject, "Ann_*1* propose un horaire pour votre partie de blitz"},
		{"the email", got.mail.Text, "Ann_*1* propose le samedi 2 janvier 2027, 18:00 (Europe/Paris) pour votre partie de blitz (Blitz Cup 2027, ronde 3)."},
		{"the email's message", got.mail.Text, "Ann_*1* a écrit :\n\nEvening? **ok**\n"},
		{"the email's link, to the game in French", got.mail.Text, "https://site.test/fr/blitz/?t=cup&e=2027#your-game"},
		{"why it came", got.mail.Text, "Vous recevez cet e-mail car vous jouez dans Blitz Cup 2027, ronde 3."},
		{"the link that stops them", got.mail.Text, "https://site.test/fr/account/unsubscribe/#00000000-0000-4000-8000-000000000001"},
		{"where to choose", got.mail.Text, "https://site.test/fr/account/#notifications"},
		{"the push notice's title", got.title, "Ann_*1* propose un horaire"},
		{"the push notice's link", got.path, "/fr/blitz/?t=cup&e=2027#your-game"},
		{"the push notice's message", got.body, "Ann_*1* a écrit : Evening? **ok**"},
	} {
		if !strings.Contains(tc.text, tc.want) {
			t.Errorf("%s = %q, want it to hold %q", tc.what, tc.text, tc.want)
		}
	}
	if got.mail.Headers["List-Unsubscribe"] != "<https://api.test/v1/auth/unsubscribe/00000000-0000-4000-8000-000000000001>" || got.mail.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Errorf("the email's headers = %v, want a one-click unsubscribe to the api with Bob's token", got.mail.Headers)
	}
	if got.mail.To != "bob@example.test" || got.mail.HTML != "" {
		t.Errorf("the email goes to %q with HTML %q, want bob@example.test as plain text alone", got.mail.To, got.mail.HTML)
	}
}

func TestATimeNoticeOnDiscordShowsNamesAndTheMessageAsTyped(t *testing.T) {
	dm := blitzTimeTexts(aProposal(), "https://site.test", "https://api.test").dm
	for _, want := range []string{`Ann\_\*1\*`, `Evening? \*\*ok\*\*`, "https://site.test/fr/blitz/?t=cup&e=2027#your-game"} {
		if !strings.Contains(dm, want) {
			t.Errorf("the Discord message = %q, want it to hold %q", dm, want)
		}
	}
}

func TestAnAcceptanceSaysSoWithoutAMessage(t *testing.T) {
	n := aProposal()
	n.Agreed, n.Message, n.Language, n.Zone, n.From = true, "", "", "Australia/Sydney", "Bob"
	got := blitzTimeTexts(n, "https://site.test/", "https://api.test/")
	for _, tc := range []struct{ what, text, want string }{
		{"the subject", got.mail.Subject, "Bob accepted the time of your blitz game"},
		{"the email", got.mail.Text, "Bob accepted Sunday 3 January 2027, 04:00 (Australia/Sydney) for your blitz game in Blitz Cup 2027, round 3."},
		{"the email's link, in English", got.mail.Text, "https://site.test/blitz/?t=cup&e=2027#your-game"},
		{"the push notice's title", got.title, "Bob accepted your time"},
	} {
		if !strings.Contains(tc.text, tc.want) {
			t.Errorf("%s = %q, want it to hold %q", tc.what, tc.text, tc.want)
		}
	}
	if strings.Contains(got.mail.Text, "wrote") {
		t.Errorf("the email = %q, want no message", got.mail.Text)
	}
}

func TestAnAcceptanceInFrench(t *testing.T) {
	n := aProposal()
	n.Agreed, n.Message = true, ""
	got := blitzTimeTexts(n, "https://site.test", "https://api.test")
	for _, tc := range []struct{ what, text, want string }{
		{"the subject", got.mail.Subject, "Ann_*1* a accepté l'horaire de votre partie de blitz"},
		{"the email", got.mail.Text, "Ann_*1* a accepté le samedi 2 janvier 2027, 18:00 (Europe/Paris) pour votre partie de blitz (Blitz Cup 2027, ronde 3)."},
		{"the email's link", got.mail.Text, "Voir votre partie sur le site :\nhttps://site.test/fr/blitz/"},
		{"the push notice's title", got.title, "Ann_*1* a accepté votre horaire"},
	} {
		if !strings.Contains(tc.text, tc.want) {
			t.Errorf("%s = %q, want it to hold %q", tc.what, tc.text, tc.want)
		}
	}
}

func TestEachBlitzNoticeIsNamedForWhatItTells(t *testing.T) {
	proposed := aProposal()
	accepted := aProposal()
	accepted.Agreed = true
	later := aProposal()
	later.StartsAt = later.StartsAt.Add(time.Hour)
	tests := []struct {
		name string
		a, b string
		same bool
	}{
		{"a proposal, told again", blitzTimeTag(proposed), blitzTimeTag(aProposal()), true},
		{"a time proposed, then accepted", blitzTimeTag(proposed), blitzTimeTag(accepted), false},
		{"another time proposed", blitzTimeTag(proposed), blitzTimeTag(later), false},
		{"another match's choice", blitzChoiceTag(store.BlitzChoiceNotice{MatchID: 7}), blitzChoiceTag(store.BlitzChoiceNotice{MatchID: 8}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if (tt.a == tt.b) != tt.same {
				t.Errorf("tags %q and %q: same = %v, want %v", tt.a, tt.b, tt.a == tt.b, tt.same)
			}
		})
	}
}
