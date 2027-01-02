package main

import (
	"strings"
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestAChoiceNoticeNamesBothWinnersAndWhoIsMetByDefault(t *testing.T) {
	n := store.BlitzChoiceNotice{MatchID: 9, Slug: "cup", Name: "Blitz Cup", Edition: "2027", Round: 3, Options: []string{"Fay_*6*", "Eve"},
		Language: "fr", Zone: "Europe/Paris", Email: "cy@example.test", Unsubscribe: "00000000-0000-4000-8000-000000000003"}
	got := blitzChoiceTexts(n, "https://site.test", "https://api.test")
	for _, tc := range []struct{ what, text, want string }{
		{"the subject", got.mail.Subject, "Choisissez votre adversaire de blitz"},
		{"the email", got.mail.Text, "C'est à vous de choisir votre adversaire pour Blitz Cup 2027, ronde 3 : Fay_*6* ou Eve."},
		{"the email's default", got.mail.Text, "vous affrontez Fay_*6*."},
		{"the email's link, to the game in French", got.mail.Text, "https://site.test/fr/blitz/?t=cup&e=2027#your-game"},
		{"the link that stops them", got.mail.Text, "https://site.test/fr/account/unsubscribe/#00000000-0000-4000-8000-000000000003"},
		{"the Discord message, names escaped", got.dm, `Fay\_\*6\* ou Eve`},
		{"the push notice's title", got.title, "Choisissez votre adversaire de blitz"},
		{"the push notice", got.body, "Fay_*6* ou Eve, pour Blitz Cup 2027, ronde 3. Sans choix, vous affrontez Fay_*6*."},
		{"the push notice's link", got.path, "/fr/blitz/?t=cup&e=2027#your-game"},
	} {
		if !strings.Contains(tc.text, tc.want) {
			t.Errorf("%s = %q, want it to hold %q", tc.what, tc.text, tc.want)
		}
	}
	if got.mail.To != "cy@example.test" || got.mail.Headers["List-Unsubscribe"] != "<https://api.test/v1/auth/unsubscribe/00000000-0000-4000-8000-000000000003>" {
		t.Errorf("the email goes to %q with headers %v, want cy@example.test with a one-click unsubscribe", got.mail.To, got.mail.Headers)
	}
}
