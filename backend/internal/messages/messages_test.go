package messages_test

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/messages"
)

func TestOf(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"french", "fr", "fr"},
		{"simplified chinese", "zh-Hans", "zh-Hans"},
		{"english", "en", "en"},
		{"none chosen", "", "en"},
		{"one we do not have", "de", "en"},
		{"the site's path, not the code", "zh-hans", "en"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(messages.Of(tc.code)); got != tc.want {
				t.Errorf("Of(%q) = %q, want %q", tc.code, got, tc.want)
			}
		})
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct {
		name, lang, english string
		args                map[string]string
		want                string
	}{
		{"english fills its brackets", "en", "{tournament} {edition}, round {round}",
			map[string]string{"tournament": "Blitz Cup", "edition": "2027", "round": "3"}, "Blitz Cup 2027, round 3"},
		{"french", "fr", "{tournament} {edition}, round {round}",
			map[string]string{"tournament": "Blitz Cup", "edition": "2027", "round": "3"}, "Blitz Cup 2027, ronde 3"},
		{"chinese", "zh-Hans", "{tournament} {edition}, round {round}",
			map[string]string{"tournament": "Blitz Cup", "edition": "2027", "round": "3"}, "Blitz Cup 2027 第 3 轮"},
		{"a phrase not listed stays in english", "fr", "Not a listed {thing}", map[string]string{"thing": "phrase"}, "Not a listed phrase"},
		{"a value is put in once, never read as brackets", "en", "{tournament} {edition}, round {round}",
			map[string]string{"tournament": "{edition}", "edition": "E", "round": "1"}, "{edition} E, round 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := messages.Text(messages.Of(tc.lang), tc.english, tc.args); got != tc.want {
				t.Errorf("Text(%s, %q) = %q, want %q", tc.lang, tc.english, got, tc.want)
			}
		})
	}
}

func TestWhen(t *testing.T) {
	at := time.Date(2027, 1, 2, 17, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ name, lang, zone, want string }{
		{"english, on the reader's clocks", "en", "Europe/Berlin", "Saturday 2 January 2027, 18:00 (Europe/Berlin)"},
		{"french", "fr", "Europe/Paris", "samedi 2 janvier 2027, 18:00 (Europe/Paris)"},
		{"chinese", "zh-Hans", "Asia/Shanghai", "2027年1月3日星期日 01:00（Asia/Shanghai）"},
		{"across the date line", "en", "Australia/Sydney", "Sunday 3 January 2027, 04:00 (Australia/Sydney)"},
		{"a zone we cannot read is UTC", "en", "Unknown", "Saturday 2 January 2027, 17:00 (UTC)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := messages.When(messages.Of(tc.lang), at, tc.zone); got != tc.want {
				t.Errorf("When(%s, %s) = %q, want %q", tc.lang, tc.zone, got, tc.want)
			}
		})
	}
}

func TestWhenKeepsTheClocksOfTheDay(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   time.Time
		zone string
		want string
	}{
		{"northern summer", time.Date(2027, 7, 3, 16, 0, 0, 0, time.UTC), "Europe/Berlin", "Saturday 3 July 2027, 18:00 (Europe/Berlin)"},
		{"southern summer", time.Date(2027, 1, 2, 7, 0, 0, 0, time.UTC), "Australia/Sydney", "Saturday 2 January 2027, 18:00 (Australia/Sydney)"},
		{"southern winter", time.Date(2027, 7, 3, 8, 0, 0, 0, time.UTC), "Australia/Sydney", "Saturday 3 July 2027, 18:00 (Australia/Sydney)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := messages.When(messages.English, tc.at, tc.zone); got != tc.want {
				t.Errorf("When(%s) = %q, want %q", tc.zone, got, tc.want)
			}
		})
	}
}

func TestPage(t *testing.T) {
	for _, tc := range []struct{ name, lang, path, want string }{
		{"english has no folder", "en", "/blitz/?t=cup&e=2027", "https://site.test/blitz/?t=cup&e=2027"},
		{"french", "fr", "/blitz/?t=cup&e=2027", "https://site.test/fr/blitz/?t=cup&e=2027"},
		{"chinese, in the site's folder", "zh-Hans", "/account/", "https://site.test/zh-hans/account/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := messages.Page(messages.Of(tc.lang), "https://site.test/", tc.path); got != tc.want {
				t.Errorf("Page(%s, %q) = %q, want %q", tc.lang, tc.path, got, tc.want)
			}
		})
	}
}

// rows reads the translators' file of language lang, as a header's names to each row's cells.
func rows(t *testing.T, lang string) []map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("translations", lang, "8-messages.csv"))
	if err != nil {
		t.Fatal(err)
	}
	all, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("reading %s's file: %v", lang, err)
	}
	head := all[0]
	var out []map[string]string
	for _, cells := range all[1:] {
		row := map[string]string{}
		for i, name := range head {
			row[name] = cells[i]
		}
		out = append(out, row)
	}
	return out
}

var brackets = regexp.MustCompile(`\{[a-z_]+\}`)

// bracketsOf lists s's {…} names, sorted.
func bracketsOf(s string) []string {
	got := brackets.FindAllString(s, -1)
	sort.Strings(got)
	return got
}

func TestEveryTranslationKeepsItsBracketsAndEnglish(t *testing.T) {
	english := map[string]bool{}
	for _, r := range rows(t, "en") {
		english[r["english"]] = true
	}
	for _, lang := range []string{"fr", "zh-Hans"} {
		listed := 0
		for _, r := range rows(t, lang) {
			if !english[r["english"]] {
				t.Errorf("%s: %q is not in en's list", lang, r["english"])
				continue
			}
			listed++
			want := strings.Join(bracketsOf(r["english"]), " ")
			for _, col := range []string{"automatic", "correction"} {
				if r[col] != "" && strings.Join(bracketsOf(r[col]), " ") != want {
					t.Errorf("%s %s of %q = %q, which has brackets %v, want %s", lang, col, r["english"], r[col], bracketsOf(r[col]), want)
				}
			}
		}
		if listed != len(english) {
			t.Errorf("%s lists %d of en's %d phrases", lang, listed, len(english))
		}
	}
}
