/** The settings of a blitz edition's page: their summary, and the cards that set its organisers, thread text, points, pairing, games and format. */
import { useState, type SubmitEvent } from 'react';
import { FIRST_METHODS, LATER_METHODS, ORDERS, PAIRING_METHODS, fixedByLabel, formatLabel, pairingSummary, ranksFixedBy, methodText, type PairingMethod } from '@ttac/shared/blitz';
import * as req from '../lib/admin-requests';
import { CARD_SETS, GAME_RULES, GAME_SPEEDS, editionFormatWarnings, formatAdvice, formatLocks, gamesSummary, pairingFields, pointsChanged, pointsForm, pointsFrom, settingsRows, type PointsForm } from '../lib/blitz-page';
import { organiserChoices, threadTextSavable, type ThreadText } from '../lib/blitz-deadlines';
import { outcomeOf, shownAt } from '../lib/outcome';
import Notice from './Notice';
import PeoplePick from './PeoplePick';
import { plural } from '@ttac/shared/numbers';
import Note from '@ttac/shared/Note';
import { type Props } from './BlitzEditionProps';

/** EditionSettings sums up the edition's settings in a list, with the format's warnings, under one Edit settings button in its header that opens every setting's form together. Each form saves on its own; closed, the forms stay mounted, so what is half typed is kept. */
export function EditionSettings(props: Props) {
  const [editing, setEditing] = useState(false);
  return (
    <div className="admin-subsection">
      <div className="settings-head">
        <h3>Settings</h3>
        <button type="button" className="btn-antique" aria-expanded={editing} aria-controls="edition-settings-forms" onClick={() => setEditing(!editing)}>
          {editing ? 'Close settings' : 'Edit settings'}
        </button>
      </div>
      {!editing && (
        <>
          <dl className="settings-summary">
            {settingsRows(props.ed).map((r) => (
              <div key={r.key}>
                <dt>{r.key}</dt>
                <dd>{r.value}</dd>
              </div>
            ))}
          </dl>
          <FormatWarnings warnings={editionFormatWarnings(props.ed)} />
        </>
      )}
      <div id="edition-settings-forms" className="settings-forms" hidden={!editing}>
        <h4>Format</h4>
        <FormatPanel {...props} />
        <h4>Points</h4>
        <PointsPanel key={JSON.stringify(props.ed.points)} {...props} />
        <h4>Pairing</h4>
        <PairingPanel key={JSON.stringify(props.ed.pairing)} {...props} />
        <h4>Games</h4>
        <GamesPanel key={JSON.stringify(props.ed.games)} {...props} />
        <h4>Organisers</h4>
        <OrganisersPanel {...props} />
        <h4>Thread text</h4>
        <ThreadTextPanel key={`${props.ed.thread_text.message}\n${props.ed.thread_text.no_discord}`} {...props} />
      </div>
    </div>
  );
}

/** FormatWarnings shows warnings about a format, one note each. */
function FormatWarnings({ warnings }: { warnings: readonly string[] }) {
  return warnings.map((w) => (
    <Note key={w}>{w}</Note>
  ));
}

/** OrganisersPanel lists the members every round's Discord threads tell players to ping, removes one, and adds a member found by their username. */
function OrganisersPanel({ at, ed, onReload, outcome, say }: Props) {
  const [typed, setTyped] = useState('');
  const change = async (r: req.Request, done: string) => {
    const res = await req.send(r);
    say(outcomeOf(res, done, 'organisers'));
    if (res.ok) setTyped('');
    await onReload();
  };
  return (
    <>
      <p className="muted">Each game&apos;s Discord thread tells its players to ping them, by Discord username.</p>
      {ed.organisers.length === 0 && <p className="muted">None yet.</p>}
      {ed.organisers.length > 0 && (
        <ul className="organiser-list">
          {ed.organisers.map((o) => (
            <li key={o.member}>
              {o.name} <span className="muted">{o.discord_name === '' ? 'no Discord username yet' : `@${o.discord_name}`}</span>{' '}
              <button type="button" className="btn-antique" onClick={() => void change(req.removeBlitzOrganiser(at.slug, at.edition, o.member), `${o.name} no longer organises it.`)}>
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="admin-add">
        <PeoplePick
          label="Add an organiser"
          value={typed}
          placeholder="Type a member's name"
          choices={(found) => organiserChoices(found, ed.organisers)}
          refresh={ed}
          onChange={setTyped}
          onPick={(o) => void change(req.addBlitzOrganiser(at.slug, at.edition, Number(o.key)), `${o.label} organises it now.`)}
        />
      </div>
      <Notice outcome={shownAt(outcome, 'organisers')} onClose={() => say(null)} />
    </>
  );
}

/** ThreadTextPanel edits what each game's Discord thread says, the welcome message and the sentence for a player without Discord, and resets it to the default. Keyed by the saved text, so a save or reset starts the form again from it. */
function ThreadTextPanel({ at, ed, onReload, outcome, say }: Props) {
  const saved = ed.thread_text;
  const [form, setForm] = useState<ThreadText>({ message: saved.message, no_discord: saved.no_discord });
  const send = async (r: req.Request, done: string) => {
    const res = await req.send(r);
    say(outcomeOf(res, done, 'thread text'));
    await onReload();
  };
  return (
    <>
      <p className="muted">
        Each round&apos;s threads file lists its games first, then a thread per game: the message, then whom to ping, then the sentence for each player without Discord. Wherever they
        appear, {'{players}'} becomes the two players, by Discord username (their TTA username without one), {'{deadline}'} the round&apos;s deadline, on each reader&apos;s clock,
        and {'{name}'} the TTA username of the player without Discord. Leave a box empty to leave it out.
      </p>
      <div className="note-box">
        <label htmlFor="thread-message">Message</label>
        <textarea id="thread-message" className="input-antique" rows={5} maxLength={1500} value={form.message} onChange={(e) => setForm({ ...form, message: e.target.value })} />
      </div>
      <div className="note-box">
        <label htmlFor="thread-no-discord">For a player without Discord</label>
        <textarea id="thread-no-discord" className="input-antique" rows={3} maxLength={300} value={form.no_discord} onChange={(e) => setForm({ ...form, no_discord: e.target.value })} />
      </div>
      <div className="note-actions">
        <button type="button" className="btn-antique" disabled={!threadTextSavable(form, saved)} onClick={() => void send(req.setBlitzThreadText(at.slug, at.edition, form), 'Thread text saved.')}>
          Save
        </button>
        {saved.edited && (
          <button type="button" className="btn-antique" onClick={() => void send(req.resetBlitzThreadText(at.slug, at.edition), 'Thread text back to the default.')}>
            Reset to default
          </button>
        )}
      </div>
      <Notice outcome={shownAt(outcome, 'thread text')} onClose={() => say(null)} />
    </>
  );
}

const KNOCKOUTS = [0, 2, 4, 8, 16, 32];

// The points form's fields, in the order the summary lists them.
const POINT_FIELDS: { key: keyof PointsForm; label: string }[] = [
  { key: 'win', label: 'Win' },
  { key: 'draw', label: 'Draw' },
  { key: 'loss', label: 'Loss' },
  { key: 'forfeit_win', label: 'Forfeit win' },
  { key: 'forfeit_loss', label: 'Forfeit loss' },
  { key: 'bye', label: 'Bye' },
  { key: 'skip', label: 'Skip' },
];

/** PointsPanel sets what each outcome of the edition is worth, and resets them to FIDE's, until the knockout has a round. Keyed by the saved points, so a save or reset starts the form again from them. */
function PointsPanel({ at, ed, onReload, outcome, say }: Props) {
  const [form, setForm] = useState<PointsForm>(pointsForm(ed.points));
  const locked = ed.rounds.some((r) => r.kind === 'knockout');
  const send = async (r: req.Request, done: string) => {
    const res = await req.send(r);
    say(outcomeOf(res, done, 'points'));
    await onReload();
  };
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    void send(req.setBlitzPoints(at.slug, at.edition, pointsFrom(form)), 'Points saved.');
  };
  return (
    <>
      <p className="muted">
        0 to 10 in halves. The standings, the next pairing and the bye follow at once; rounds already paired stay. A ruled draw scores as a draw, and &ldquo;both
        lose&rdquo; as a forfeit loss each.
      </p>
      {locked && <p className="muted">The knockout has started: the points no longer change.</p>}
      <form className="admin-add" onSubmit={save}>
        {POINT_FIELDS.map((f) => (
          <label key={f.key}>
            {f.label}
            <input
              className="input-antique"
              type="number"
              min={0}
              max={10}
              step={0.5}
              required
              disabled={locked}
              value={form[f.key]}
              onChange={(e) => setForm({ ...form, [f.key]: e.target.value })}
            />
          </label>
        ))}
        <button type="submit" className="btn-antique" disabled={locked || !pointsChanged(pointsFrom(form), ed.points)}>
          Save
        </button>
        {!ed.fide_points && (
          <button type="button" className="btn-antique" disabled={locked} onClick={() => void send(req.resetBlitzPoints(at.slug, at.edition), "Points back to FIDE's.")}>
            Reset to FIDE&apos;s
          </button>
        )}
      </form>
      <Notice outcome={shownAt(outcome, 'points')} onClose={() => say(null)} />
    </>
  );
}

/** PairingPanel sets how the edition's Swiss rounds are paired: round 1's method and order, and the later rounds' when there are any; an order shows while its method is not Random, and once round 1 has fixed the starting ranks only what fixed them and random are offered (pairingFields). Keyed by the saved pairing, so a save starts the form again from it. */
function PairingPanel({ at, ed, onReload, outcome, say }: Props) {
  const [pairing, setPairing] = useState(ed.pairing);
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await req.send(req.setBlitzPairing(at.slug, at.edition, pairing));
    say(outcomeOf(r, `Pairing saved: ${pairingSummary(pairing)}.`, 'pairing'));
    await onReload();
  };
  const fields = pairingFields(pairing, ed.format.swiss_rounds, ed.ranks_fixed_by);
  const method = (label: string, key: 'first' | 'later', methods: readonly PairingMethod[]) => (
    <label>
      {label}
      <select className="input-antique" value={pairing[key]} onChange={(e) => setPairing({ ...pairing, [key]: methods.find((m) => m === e.target.value) ?? pairing[key] })}>
        {methods.map((m) => (
          <option key={m} value={m}>
            {PAIRING_METHODS[m].label}
          </option>
        ))}
      </select>
    </label>
  );
  const order = (label: string, key: 'first_order' | 'later_order') => (
    <label>
      {label}
      <select className="input-antique" value={pairing[key]} onChange={(e) => setPairing({ ...pairing, [key]: fields.orders.find((o) => o === e.target.value) ?? pairing[key] })}>
        {ORDERS.filter((o) => fields.orders.includes(o.value)).map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  );
  const fixed = fixedByLabel(ed.ranks_fixed_by);
  return (
    <>
      <form className="admin-add" onSubmit={(e) => void save(e)}>
        {method('Round 1', 'first', FIRST_METHODS)}
        {fields.firstOrder && order('Round 1 order', 'first_order')}
        {fields.later && method('Later rounds', 'later', LATER_METHODS)}
        {fields.laterOrder && order('Later rounds order', 'later_order')}
        <button type="submit" className="btn-antique">
          Save
        </button>
      </form>
      <Notice outcome={shownAt(outcome, 'pairing')} onClose={() => say(null)} />
      <p className="muted round-hint">Round 1: {methodText(pairing.first, 'first', pairing.first_order)}</p>
      {fields.later && <p className="muted round-hint">Later rounds: {methodText(pairing.later, 'later', pairing.later_order)}</p>}
      {fixed === null && (
        <p className="muted round-hint">
          Starting ranks are fixed for everyone when round 1 is paired, {fixedByLabel(ranksFixedBy(pairing))}: by rating is highest first, unrated players last, then by name; by lot is lots drawn for everyone. A late entrant is slotted in the same way. After that an order can only be what fixed them, or random.
        </p>
      )}
      {fixed !== null && <p className="muted round-hint">Starting ranks were fixed {fixed} when round 1 was paired: the Entrants tab shows them. To fix them again, delete the edition&apos;s rounds.</p>}
      <p className="muted round-hint">Nobody meets the same opponent twice. The next round paired follows this; rounds already paired keep their method and order.</p>
    </>
  );
}

/** GamesPanel sets how the edition's games are made: by its players, or on CGE at a speed, card set, rules and reserve, with how long a player's ready lasts. Keyed by the saved settings, so a save starts the form again from them. */
function GamesPanel({ at, ed, onReload, outcome, say }: Props) {
  const [games, setGames] = useState(ed.games);
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await req.send(req.setBlitzGames(at.slug, at.edition, games));
    say(outcomeOf(r, `Games saved: ${gamesSummary(games)}.`, 'games'));
    await onReload();
  };
  const onCGE = games.speed !== null;
  return (
    <>
      <form className="admin-add" onSubmit={(e) => void save(e)}>
        <label>
          Made by
          <select
            className="input-antique"
            value={games.speed ?? ''}
            onChange={(e) => setGames({ ...games, speed: GAME_SPEEDS.find((s) => s === e.target.value) ?? null })}
          >
            <option value="">the players</option>
            {GAME_SPEEDS.map((s) => (
              <option key={s} value={s}>
                CGE, {s}
              </option>
            ))}
          </select>
        </label>
        {onCGE && (
          <>
            <label>
              Card set
              <select className="input-antique" value={games.card_set} onChange={(e) => setGames({ ...games, card_set: CARD_SETS.find((c) => c === e.target.value) ?? games.card_set })}>
                {CARD_SETS.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Rules
              <select className="input-antique" value={games.rules} onChange={(e) => setGames({ ...games, rules: GAME_RULES.find((r) => r === e.target.value) ?? games.rules })}>
                {GAME_RULES.map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Reserve seconds
              <input
                className="input-antique"
                type="number"
                min={60}
                max={86400}
                value={games.reserve_seconds ?? ''}
                onChange={(e) => setGames({ ...games, reserve_seconds: e.target.value === '' ? null : Number(e.target.value) })}
              />
            </label>
            <label>
              Ready lasts (minutes)
              <input className="input-antique" type="number" min={1} max={60} value={games.ready_minutes} onChange={(e) => setGames({ ...games, ready_minutes: Number(e.target.value) })} />
            </label>
          </>
        )}
        <button type="submit" className="btn-antique">
          Save
        </button>
      </form>
      <Notice outcome={shownAt(outcome, 'games')} onClose={() => say(null)} />
      <p className="muted round-hint">
        {onCGE
          ? 'Once both players say they are ready, inside the ready time, the game is made on CGE and starts a minute later, and its result is recorded when it finishes. Game 1 and game 3 go first by lot; in game 2 the other player goes first. A blank reserve is the speed’s own.'
          : 'Players agree a time and play on CGE; an organiser records each game with its share code.'}
      </p>
    </>
  );
}

/** FormatPanel sets the edition's Swiss rounds and knockout size until the knockout starts, and its third-place match until the final is paired. */
function FormatPanel({ at, ed, onReload, outcome, say }: Props) {
  const [format, setFormat] = useState(ed.format);
  const locks = formatLocks(ed);
  const locked = locks.rounds;
  const advice = formatAdvice(format, ed.entrants.filter((e) => e.status === 'active').length);
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await req.send(req.setBlitzFormat(at.slug, at.edition, format));
    say(outcomeOf(r, `Format saved: ${formatLabel(format)}.`, 'format'));
    await onReload();
  };
  return (
    <>
      {locked && (
        <p className="muted">
          {locks.thirdPlace ? 'The final is paired: the format no longer changes.' : 'The knockout has started: only the third-place match can still change, until the final is paired.'}
        </p>
      )}
      <form className="admin-add" onSubmit={(e) => void save(e)}>
        <label>
          Swiss rounds
          <input
            className="input-antique"
            type="number"
            min={1}
            max={30}
            value={format.swiss_rounds}
            disabled={locked}
            onChange={(e) => setFormat({ ...format, swiss_rounds: Number(e.target.value) })}
          />
        </label>
        <label>
          Knockout
          <select className="input-antique" value={format.knockout_size} disabled={locked} onChange={(e) => setFormat({ ...format, knockout_size: Number(e.target.value) })}>
            {KNOCKOUTS.map((n) => (
              <option key={n} value={n}>
                {n === 0 ? 'none' : `top ${n}`}
              </option>
            ))}
          </select>
        </label>
        <label className="check-inline" title="The semi-finals' losers play for third, beside the final">
          <input
            type="checkbox"
            checked={format.third_place}
            disabled={locks.thirdPlace || format.knockout_size < 4}
            onChange={(e) => setFormat({ ...format, third_place: e.target.checked })}
          />
          <span>Third-place match</span>
        </label>
        <button type="submit" className="btn-antique" disabled={locks.thirdPlace}>
          Save
        </button>
      </form>
      <Notice outcome={shownAt(outcome, 'format')} onClose={() => say(null)} />
      {!locked && (
        <p className="muted round-hint">
          Up to {advice.limit} Swiss {plural(advice.limit, 'round')} can always be paired without anyone meeting twice.
        </p>
      )}
      {!locked && <FormatWarnings warnings={advice.warnings} />}
    </>
  );
}
