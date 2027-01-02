// Telling a blitz stepladder's seed it is their turn to choose their opponent: by email, Discord and push, in their
// language, with the two winners, the one they meet by default, and a link to the game.
package main

import (
	"strconv"

	"ttacommunity/backend/internal/discordbot"
	"ttacommunity/backend/internal/messages"
	"ttacommunity/backend/internal/store"
)

// blitzChoiceTexts writes n for its player, linking to the site at site, with a one-click unsubscribe to the api at
// api. Names are plain text: as typed in the email and the push notice, escaped on Discord.
func blitzChoiceTexts(n store.BlitzChoiceNotice, site, api string) blitzNoticeText {
	lang := messages.Of(n.Language)
	var first, second string
	if len(n.Options) == 2 {
		first, second = n.Options[0], n.Options[1]
	}
	args := map[string]string{
		"first": first, "second": second,
		"where": messages.Text(lang, "{tournament} {edition}, round {round}",
			map[string]string{"tournament": n.Name, "edition": n.Edition, "round": strconv.Itoa(n.Round)}),
	}
	game := blitzGamePage(n.Slug, n.Edition)
	path, link := messages.Page(lang, "", game), messages.Page(lang, site, game)
	said := messages.Text(lang, "It is your turn to choose your opponent for {where}: {first} or {second}.", args) + " " +
		messages.Text(lang, "If you do not choose before the round is paired, you meet {first}.", args)
	next := messages.Text(lang, "Choose on the site:", nil)
	subject := messages.Text(lang, "Choose your blitz opponent", nil)
	return blitzNoticeText{
		mail:  blitzMail(lang, n.Email, n.Unsubscribe, subject, said+"\n\n"+next+"\n"+link+"\n", args["where"], site, api),
		dm:    "⚡ " + discordbot.EscapeMarkdown(said) + "\n" + next + " " + link,
		title: subject,
		body:  messages.Text(lang, "{first} or {second}, for {where}. Without a choice, you meet {first}.", args),
		path:  path,
	}
}
