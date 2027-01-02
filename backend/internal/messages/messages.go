// Package messages writes what we send a player (emails, Discord messages, browser notices) in their language: the
// texts are in translations/<language>/8-messages.csv, in the site's translators' format, with English the fallback.
package messages

import (
	"bytes"
	"embed"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Lang is a language we write in, by the site's code for it.
type Lang string

// The languages we write in.
const (
	English  Lang = "en"
	French   Lang = "fr"
	Chinese  Lang = "zh-Hans"
	fileName      = "8-messages.csv"
)

// folders are each language's folder in the site's addresses.
var folders = map[Lang]string{English: "", French: "/fr", Chinese: "/zh-hans"}

// Of is the language of code, as an account saves it: English for none or one we do not write.
func Of(code string) Lang {
	if _, ok := folders[Lang(code)]; ok {
		return Lang(code)
	}
	return English
}

//go:embed translations/*/8-messages.csv
var files embed.FS

// texts are each language's translations, English to its text.
var texts = load()

// load reads each language's file: a phrase's correction, else its automatic translation. A broken file is a
// panic at start, since the files are built in.
func load() map[Lang]map[string]string {
	out := map[Lang]map[string]string{}
	for lang := range folders {
		if lang == English {
			continue
		}
		b, err := files.ReadFile("translations/" + string(lang) + "/" + fileName)
		if err != nil {
			panic(fmt.Sprintf("messages: %s: %v", lang, err))
		}
		all, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff")))).ReadAll()
		if err != nil || len(all) == 0 || len(all[0]) < 5 || all[0][1] != "english" || all[0][3] != "automatic" || all[0][4] != "correction" {
			panic(fmt.Sprintf("messages: %s's file is not the translators' format: %v", lang, err))
		}
		got := map[string]string{}
		for _, row := range all[1:] {
			if t := strings.TrimSpace(row[4]); t != "" {
				got[row[1]] = t
			} else if t := strings.TrimSpace(row[3]); t != "" {
				got[row[1]] = t
			}
		}
		out[lang] = got
	}
	return out
}

// Text is english in lang, its {name}s filled from args; a phrase not translated is English.
func Text(lang Lang, english string, args map[string]string) string {
	s := english
	if t, ok := texts[lang][english]; ok {
		s = t
	}
	if len(args) == 0 {
		return s
	}
	pairs := make([]string, 0, 2*len(args))
	for k, v := range args {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// When writes at on zone's clocks in lang's style, naming the zone; a zone we cannot read is UTC.
func When(lang Lang, at time.Time, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		loc, zone = time.UTC, "UTC"
	}
	t := at.In(loc)
	return Text(lang, "{weekday} {day} {month} {year}, {clock} ({zone})", map[string]string{
		"weekday": Text(lang, t.Weekday().String(), nil),
		"day":     strconv.Itoa(t.Day()),
		"month":   Text(lang, t.Month().String(), nil),
		"year":    strconv.Itoa(t.Year()),
		"clock":   t.Format("15:04"),
		"zone":    zone,
	})
}

// Page is the site's page at path (an English address, from /) in lang, on the site at origin.
func Page(lang Lang, origin, path string) string {
	return strings.TrimRight(origin, "/") + folders[lang] + path
}
