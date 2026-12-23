# Translating the site

Each language has a folder, with one file per group of text. The first two
groups are ready:

| File | What is in it |
|---|---|
| `1-game-terms.csv` | Words that must be the same everywhere. **Please do this one first** |
| `2-ui-basic.csv` | Buttons, labels, menus and table headings |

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
- Use the words the game itself uses in your language
- Keep buttons and table headings short: they have little room
- Names of players and tournaments stay as they are
- Do not add, remove or rename columns. The order of the rows does not matter
- Not sure? Leave `checked` empty and write a comment

Send the file back as CSV, with the same file name.

## For maintainers

Check a file that came back, then put it in its language's folder:

```bash
cd web/site
node scripts/translations.mjs ~/Downloads/2-ui-basic.csv
```

It names every phrase that is missing, changed or has lost a `{…}`. Run
without a file, it checks every file here, as CI does. The English lists are
in `en/`. Arrows, emoji and other symbols around a phrase are not in them: a
spreadsheet reads a cell that starts with `+`, `-` or `=` as a formula.
