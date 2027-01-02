# Translating the site

Each language has a folder, with one file per group of text. Do them in this
order; each is useful without the ones after it:

| File | What is in it |
|---|---|
| `1-game-terms.csv` | Words that must be the same everywhere. **Please do this one first** |
| `2-ui-basic.csv` | Buttons, labels, menus and table headings |
| `3-ui-info.csv` | Descriptions, hints and messages |
| `4-server-messages.csv` | What the server says when something is refused. **Not used yet**: these show in English |
| `5-faq.csv` | The FAQ, and TTA Pulse's guide and FAQ |
| `6-methodology.csv` | The mathematics of the ratings. For someone at ease with statistics |
| `7-privacy-and-terms.csv` | The privacy page and the terms of use. Exact meaning matters most here |
| `8-messages.csv` | What we send a player: emails, Discord messages and browser notices. It lives with the server's code, in `backend/internal/messages/translations/` |

News, and the posts in Discord's channels and threads, stay in English. What we send one player is
written in the language they chose on the site (`8-messages.csv`).

The languages so far: `zh-Hans` (Simplified Chinese) and `fr` (French).

## For translators

Open the file in Google Sheets, Excel or LibreOffice. Each row is one phrase.

| Column | What to do |
|---|---|
| `where` | The page it is on. Leave it |
| `english` | The English. **Do not change it**: it is how we match your row |
| `note` | What the phrase means, where it could be unclear. Leave it |
| `automatic` | A computer's translation. Leave it |
| `correction` | Your translation, when the automatic one is wrong. Empty when it is right |
| `checked` | `yes` once you have read the row |
| `comments` | Anything you want to tell us |

- **Keep words in curly brackets exactly as they are**: `{player} won`
  becomes `{player} hat gewonnen`. The site puts a name or number there. You
  may move them within the sentence
- **Keep marks such as `<1>` and `</1>`**, around the words that mean the same:
  `See the <1>guide</1>` becomes `Siehe den <1>Leitfaden</1>`. They make a
  link or bold text
- **Leave formulas alone**: everything from one `$` to the next, such as
  `$\mu = 1500$`
- Use the words the game itself uses in your language
- Keep buttons and table headings short: they have little room
- **These stay in English**, inside a sentence too: player titles and divisions
  (World Champion, Grandmaster, Gold, Emperor…), and the names of tournaments
  (World Championship, Grand Slam…), groups, games and players. Medals and
  colours are translated
- Do not add, remove or rename columns. The order of the rows does not matter
- Not sure? Leave `checked` empty and write a comment

Send the file back as CSV, with the same file name.

## For maintainers

Check a file that came back, then put it in its language's folder:

```bash
cd web/site
node scripts/translations.mjs ~/Downloads/2-ui-basic.csv
```

It names every phrase that is changed or has lost a `{…}`, a `<1>` or a
formula, and counts those not translated yet. Run without a file, it checks
every file here, and that every phrase the pages use is listed, as CI does. The English lists are
in `en/`. Arrows, emoji and other symbols around a phrase are not in them: a
spreadsheet reads a cell that starts with `+`, `-` or `=` as a formula.

The site shows a phrase's `correction`, else its `automatic` translation, else
the English. So new text can go live before it is translated.

To add text to a page, write the English in the code and add it to a list in
`en/` (2 for buttons, labels and headings, 3 for sentences):

| In | Write |
|---|---|
| React, and `lib/` | `tr('Page {page} of {pages}', { page, pages })` |
| React, with a link or bold text inside | `<Tr text="See the <1>guide</1>" parts={[(words) => <a href="/ratings/faq/">{words}</a>]} />` |
| An `.astro` file | the same `tr`, from `translatorFor(languageOf(Astro.currentLocale).code)` |

A counted word is two phrases, `{count} game` and `{count} games`: write
`counted(n, 'game')`. A word the code compares (`unit === 'Seed'`) stays in
English until it is shown.

Write links with their English address: `lib/language-links.ts` keeps a
reader in their language. Code that goes to a page itself uses `herePath`.

The documents (5 and 6: `src/content/faq/`, `src/content/pulse/` and
`methodology.mdx`) have no `tr`: write plain MDX. The build looks each
paragraph, heading and table cell up in the lists (`src/lib/translate-mdx.ts`).
After a change to the English, that paragraph shows in English and the build
prints `not translated: "…"`: put that text in `en/`, and its translation in
each language's file, in place of the old one.

`8-messages.csv` is read by the api, not the site: `node scripts/translations.mjs` does not check it,
and `go test ./internal/messages` does (every phrase listed in each language, with its `{…}`). Write the English
in the Go code, as `messages.Text(lang, "{player} accepted your time", args)`, and add it to `en/` there and to
each language's file. A date is `messages.When`, a link to a page `messages.Page`.

To add a language: a folder here, and one in `backend/internal/messages/translations/` with a line in
`backend/internal/messages/messages.go`, a line in `src/lib/languages.ts`, one in
`astro.config.mjs`, and its folder in the layout's script (whose hash is in
`public/_headers`).
