// /time: a Discord timestamp for a time on the asker's clock, and the suggestions shown while it is typed.
package httpapi

import (
	"context"
	"strings"

	"ttacommunity/backend/internal/discordbot"
)

// timeReply is the timestamp for the time, day and zone given, the zone being the one saved on the site when none
// is typed: the code alone with a preview to the asker, or for everyone when shared. It tells the asker alone what
// it cannot read.
func (s *server) timeReply(ctx context.Context, i DiscordInteraction) DiscordReply {
	typedClock := strings.TrimSpace(stringOption(i, "time"))
	c, err := discordbot.ReadClock(typedClock)
	if err != nil {
		return discordText("Can't read the time "+discordbot.EscapeMarkdown(typedClock)+": type it as 19:30, 1930, 7:30pm or 7pm.", true)
	}
	z, refusal := s.timeZone(ctx, i)
	if refusal != nil {
		return *refusal
	}
	now := s.now()
	at, err := discordbot.Next(c, z, now)
	if typedDay := strings.TrimSpace(stringOption(i, "date")); typedDay != "" {
		day, dayErr := discordbot.ReadDay(typedDay, z, now)
		if dayErr != nil {
			return discordText(discordbot.EscapeMarkdown(typedDay)+" is not a day: pick one of the suggestions, or type a date such as 2027-01-09.", true)
		}
		at, err = discordbot.At(day, c, z)
	}
	if err != nil {
		return discordText(discordbot.TimeProblem(err, c.String(), z.Name), true)
	}
	if shareOption(i) {
		return discordText(discordbot.StampShared(at, z), false)
	}
	r := discordText(discordbot.StampCode(at), true)
	r.Data.Embeds = &[]DiscordEmbed{{Description: discordbot.StampPreview(at, z, now)}}
	return r
}

// timeZone is the zone typed, else the one the asker saved on the site, or the reply to give the asker alone: for
// a zone it cannot read, none saved, or the accounts not answering.
func (s *server) timeZone(ctx context.Context, i DiscordInteraction) (discordbot.Zone, *DiscordReply) {
	if typed := strings.TrimSpace(stringOption(i, "zone")); typed != "" {
		z, err := discordbot.ReadZone(typed)
		if err != nil {
			r := discordText(discordbot.EscapeMarkdown(typed)+" is not a time zone: pick one of the suggestions, or type an offset such as +10 or -5.", true)
			return discordbot.Zone{}, &r
		}
		return z, nil
	}
	saved, err := s.savedZone(ctx, i)
	if err != nil {
		r := s.notAnswering(ctx, err)
		return discordbot.Zone{}, &r
	}
	z, ok := discordbot.SavedZone(saved)
	if !ok {
		r := discordText("No time zone is saved for you: type one, such as `zone:+10` or `zone:Europe/Berlin`, or save yours on "+
			strings.TrimSuffix(s.discord.Site(), "/")+"/account/ (signed in with Discord).", true)
		return discordbot.Zone{}, &r
	}
	return z, nil
}

// savedZone is the zone the asker saved on the site, or "" for none or when Discord did not say who asked.
func (s *server) savedZone(ctx context.Context, i DiscordInteraction) (string, error) {
	id := callerID(i)
	if id == "" {
		return "", nil
	}
	m, err := s.discord.DiscordMember(ctx, id)
	return m.Zone, err
}

// suggestTime offers, for the option being typed, how the time was read, the next week's days in the zone given
// or saved (UTC's with neither), or the zones matching, the asker's own first.
func (s *server) suggestTime(ctx context.Context, i DiscordInteraction) DiscordReply {
	name, typed := focused(i)
	var got []discordbot.Choice
	switch name {
	case "time":
		got = discordbot.ClockChoices(typed)
	case "date", "zone":
		saved, err := s.savedZone(ctx, i)
		if err != nil {
			s.log.Error("reading a Discord asker's zone failed", "request_id", requestID(ctx), "err", err)
		}
		if name == "zone" {
			got = discordbot.ZoneChoices(typed, saved, s.now())
			break
		}
		z, zErr := discordbot.ReadZone(stringOption(i, "zone"))
		if zErr != nil {
			var ok bool
			if z, ok = discordbot.SavedZone(saved); !ok {
				z, _ = discordbot.ReadZone("UTC")
			}
		}
		got = discordbot.DayChoices(typed, z, s.now())
	}
	choices := make([]DiscordChoice, 0, len(got))
	for _, c := range got {
		choices = append(choices, DiscordChoice{Name: c.Name, Value: c.Value})
	}
	return DiscordReply{Type: discordChoices, Data: &DiscordReplyData{Choices: &choices}}
}
