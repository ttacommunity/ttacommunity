/** The rounds card of a blitz edition's page, and the list of its open round's unpaired players. */
import { Fragment, useState } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { useDialog } from '@ttac/shared/Dialog';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { nextSort, sortRows, type Sort } from '@ttac/shared/sort';
import { ENTRANT_COLUMNS, PAIRING_METHODS, bestOfScore, offsetLabel, resultSummary, roundLine, roundShown, roundSummary, roundTitle, seededName, turnOrder } from '@ttac/shared/blitz';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import { type AdminBlitzEntrant } from '../lib/blitz-page';
import { publishWarning } from '../lib/blitz-deadlines';
import { outcomeOf, refused, shownAt, succeeded } from '../lib/outcome';
import { asChanges, byeTakers, gameView, matchView, canDeleteRound, canResetEdition, decidedOnly, hiddenNote, matchColumns, nextPairing, type MatchColumn, resetsOf, newestFirst, openRound, pairAction, pairCounts, partnersFor, reconcilePending, replaceableSide, reportNote, samePairs, shownAfter, unpaired, unsavedMatch, zoneGapLabel, type AdminBlitzMatch, type AdminBlitzMatchGame, type AdminBlitzRound, type Pending } from '../lib/blitz-rounds';
import InfoTip from './InfoTip';
import Notice, { NoticeRow } from './Notice';
import Note from '@ttac/shared/Note';
import AdminTable from './AdminTable';
import { type Props } from './BlitzEditionProps';
import { RoundBestOf, RoundDeadline } from './BlitzRoundControls';
import { ResultForm, ReplaceForm } from './BlitzResultForms';

type RoundView = 'round' | 'unpaired';

/** UnpairedList shows the open round's unpaired players, with what pairing them by hand needs: rating and time zone. */
function UnpairedList({ round, players }: { round: number; players: readonly AdminBlitzEntrant[] }) {
  const [rows, sort, sortBy] = useSort(players, ENTRANT_COLUMNS);
  if (players.length === 0) return <p className="muted">Everyone is paired.</p>;
  return (
    <AdminTable caption={`Round ${round}'s unpaired players`}>
      <thead>
        <tr>
          <SortHeader col="player" sort={sort} onSort={sortBy}>
            Player
          </SortHeader>
          <SortHeader col="rating" sort={sort} onSort={sortBy}>
            Rating
          </SortHeader>
          <SortHeader col="zone" sort={sort} onSort={sortBy}>
            Time zone
          </SortHeader>
        </tr>
      </thead>
      <tbody>
        {rows.map((e) => (
          <tr key={e.id}>
            <th scope="row">{e.name}</th>
            <td>{e.rating === null ? '–' : Math.round(e.rating)}</td>
            <td>
              {e.zone} <span className="muted">{offsetLabel(e.utc_offset)}</span>
            </td>
          </tr>
        ))}
      </tbody>
    </AdminTable>
  );
}

/** RoundsPanel pairs rounds, changes the open one by hand and publishes it, and shows every round newest first, each match's result recorded in a row below it. */
export function RoundsPanel({ at, ed, regions, onReload, outcome, say }: Props) {
  const dialog = useDialog();
  const [pick, setPick] = useState({ a: '', b: '', bye: '' });
  const [recording, setRecording] = useState<number | null>(null);
  const [replacing, setReplacing] = useState<number | null>(null);
  const [roundView, setRoundView] = useState<RoundView>('round');
  // toggled holds the rounds whose Show or Hide button was pressed: the newest shows its matches until then.
  const [toggled, setToggled] = useState<ReadonlySet<number>>(new Set());
  const newest = Math.max(0, ...ed.rounds.map((r) => r.number));
  const shown = (r: AdminBlitzRound) => roundShown(r.number, newest, toggled);
  const toggleRound = (n: number) => setToggled((t) => (t.has(n) ? new Set([...t].filter((x) => x !== n)) : new Set([...t, n])));
  // resultZone is the time zone a result form starts in: the browser's, then the last one a game was saved in.
  const [resultZone, setResultZone] = useState(viewerZone);
  const [zone] = useState(viewerZone);
  const byId = new Map(ed.entrants.map((e) => [e.id, e]));
  const nameOf = (id: number) => byId.get(id)?.name ?? `entrant ${id}`;
  const ratingOf = (id: number) => {
    const r = byId.get(id)?.rating ?? null;
    return r === null ? '–' : String(Math.round(r));
  };
  const open = openRound(ed.rounds);
  const hidden = hiddenNote(ed.shown, ed.name, open);
  const [matchSorts, setMatchSorts] = useState<Record<number, Sort<MatchColumn>>>({});
  const matchCols = matchColumns(nameOf, (id) => byId.get(id)?.rating ?? null);
  // A sorted row keeps i, its place in the round, which unpairing by hand goes by.
  const sortedOf = (r: AdminBlitzRound) => sortRows(shownOf(r).map((m, i) => ({ m, i })), matchCols, matchSorts[r.id] ?? null);
  const sortRound = (r: AdminBlitzRound) => (col: MatchColumn) => setMatchSorts((s) => ({ ...s, [r.id]: nextSort(s[r.id] ?? null, col, matchCols) }));
  // pending is the open round's matches as changed here and not yet saved, kept true to each reload (someone removed
  // drops out of it); null while the saved ones are shown.
  const [unsaved, setPending] = useState<Pending | null>(null);
  const pending = reconcilePending(unsaved, ed.rounds, ed.entrants);
  const shownOf = (r: AdminBlitzRound) => (pending !== null && pending.round === r.id ? pending.matches : r.matches);
  const setShown = (r: AdminBlitzRound, matches: AdminBlitzMatch[]) => {
    const shown = shownAfter(r.matches, matches);
    setPending(shown === null ? null : { round: r.id, matches: shown });
  };
  const action = pairAction(ed, open === null ? null : shownOf(open));
  const free = open === null ? [] : unpaired(ed.entrants, { number: open.number, matches: shownOf(open) });
  const counts = pairCounts(ed.entrants, open === null ? { number: 0, matches: [] } : { number: open.number, matches: shownOf(open) });
  // openSwiss is the round whose counts and unpaired players show; listingUnpaired, while its Unpaired view is chosen.
  const openSwiss = (r: AdminBlitzRound) => r.id === open?.id && r.kind === 'swiss';
  const listingUnpaired = (r: AdminBlitzRound) => openSwiss(r) && roundView === 'unpaired';
  const close = () => say(null);
  const run = async (r: req.Request, done: string, where: string, doneAt = where) => {
    const res = await req.send(r);
    say(outcomeOf(res, done, where, doneAt));
    await onReload();
    return res.ok;
  };
  const pair = async () => {
    if (action.kind === 'next') {
      await run(req.pairBlitzRound(at.slug, at.edition), `${roundTitle(action.round.number, ed.format)} paired as a draft.`, 'rounds');
      return;
    }
    if (action.kind !== 'fill' || open === null) return;
    const res = await req.send<AdminBlitzRound>(req.proposeBlitzPairing(at.slug, at.edition, open.id, { keep: asChanges(shownOf(open)) }));
    if (!res.ok) {
      say(refused(res.message, 'rounds'));
      return;
    }
    const same = shownAfter(open.matches, res.data.matches) === null;
    setShown(open, res.data.matches);
    say(succeeded(same ? 'Paired as saved: nothing to update.' : `Paired. Not saved yet: ${open.published_at === null ? 'publish' : 'update'} it, or discard.`, 'rounds'));
  };
  const addPair = (r: AdminBlitzRound) => {
    const a = Number(pick.a);
    const b = Number(pick.b);
    if (!a || !b || a === b) return;
    setPick({ ...pick, a: '', b: '' });
    setShown(r, [...shownOf(r), unsavedMatch(a, b)]);
  };
  const giveBye = (r: AdminBlitzRound) => {
    const a = Number(pick.bye);
    if (!a) return;
    setPick({ ...pick, bye: '' });
    setShown(r, [...shownOf(r).filter((m) => m.b !== null), unsavedMatch(a, null)]);
  };
  const unpair = (r: AdminBlitzRound, i: number) => setShown(r, shownOf(r).filter((_, j) => j !== i));
  const changed = (r: AdminBlitzRound) => pending !== null && pending.round === r.id && !samePairs(r.matches, pending.matches);
  const save = async (r: AdminBlitzRound, opener: HTMLElement) => {
    const warning = publishWarning(r, roundTitle(r.number, ed.format));
    if (warning !== null && !(await dialog.confirm({ ...warning, action: 'Publish anyway' }, opener))) return;
    if (changed(r) && !(await run(req.setBlitzRoundMatches(at.slug, at.edition, r.id, asChanges(shownOf(r))), 'Saved.', 'rounds'))) return;
    setPending(null);
    if (r.published_at === null) await run(req.publishBlitzRound(at.slug, at.edition, r.id), `${roundTitle(r.number, ed.format)} published.`, 'rounds');
    else if (changed(r)) say(succeeded(`${roundTitle(r.number, ed.format)} updated: the site shows it now.`, 'rounds'));
  };
  const remove = async (r: AdminBlitzRound, opener: HTMLElement) => {
    const title = roundTitle(r.number, ed.format);
    const what = r.published_at === null ? `the draft of ${title}` : `${title}, published but not yet played`;
    if (!(await dialog.confirm({ heading: `Delete ${what}?`, text: 'Pair again afterwards.', action: 'Delete round', final: true }, opener))) return;
    setPending(null);
    await run(req.deleteBlitzRound(at.slug, at.edition, r.id), `${title} deleted.`, 'rounds');
  };
  const resets = resetsOf(ed.rounds);
  const resetResult = async (r: AdminBlitzRound, m: AdminBlitzMatch, opener: HTMLElement) => {
    const pair = `${nameOf(m.a)} v ${nameOf(m.b as number)}`;
    if (!(await dialog.confirm({ heading: `Reset ${pair}?`, text: 'Its result, ruling and game go, as if never played.', action: 'Reset game', final: true }, opener))) return;
    setRecording(null);
    await run(req.resetBlitzResult(at.slug, at.edition, r.id, m.id), `${pair} reset.`, `match ${m.id}`);
  };
  const keepReport = async (r: AdminBlitzRound, m: AdminBlitzMatch, g: AdminBlitzMatchGame, opener: HTMLElement) => {
    const pair = `${nameOf(m.a)} v ${nameOf(m.b as number)}` + (m.best_of === 3 ? `, game ${g.number}` : '');
    const sure = await dialog.confirm(
      { heading: `Keep the reported result of ${pair}?`, text: 'The flag is resolved and the result stays as reported. Players still cannot change it; Reset opens it to them again.', action: 'Keep result' },
      opener,
    );
    if (!sure) return;
    await run(req.keepBlitzReport(at.slug, at.edition, r.id, m.id, g.number), `${pair}: report kept.`, `match ${m.id}`);
  };
  const setBestOf = async (r: AdminBlitzRound, m: AdminBlitzMatch, games: number) => {
    const pair = `${nameOf(m.a)} v ${nameOf(m.b as number)}`;
    await run(req.setBlitzMatchBestOf(at.slug, at.edition, r.id, m.id, games), `${pair}: ${games === 3 ? 'best of 3' : 'one game'}.`, `match ${m.id}`);
  };
  const resetRound = async (r: AdminBlitzRound, opener: HTMLElement) => {
    const title = roundTitle(r.number, ed.format);
    const sure = await dialog.confirm(
      {
        heading: `Reset every result of ${title}?`,
        text: 'Its results, rulings and games go; the pairing stays, and can then be deleted.',
        action: 'Reset round',
        final: true,
      },
      opener,
    );
    if (!sure) return;
    setRecording(null);
    await run(req.resetBlitzRound(at.slug, at.edition, r.id), `${title}'s results reset.`, `round ${r.id}`);
  };
  const resetEdition = async (opener: HTMLElement) => {
    const games = ed.rounds.flatMap((r) => r.matches).reduce((n, m) => n + m.games.length, 0);
    const what = `${ed.rounds.length} round${ed.rounds.length === 1 ? '' : 's'} and ${games} recorded game${games === 1 ? '' : 's'}`;
    const sure = await dialog.confirm(
      {
        heading: `Reset ${ed.name} ${ed.edition}?`,
        text: `This deletes ${what}, puts every dropped player back in and clears every skip. Entrants, organisers, format, points and thread text stay. It cannot be undone.`,
        action: 'Reset edition',
        final: true,
      },
      opener,
    );
    if (!sure) return;
    setPending(null);
    setRecording(null);
    await run(req.resetBlitzEdition(at.slug, at.edition), `${ed.name} ${ed.edition} reset: pair round 1 again.`, 'reset edition', 'rounds');
  };
  // choose offers the players given, the unpaired ones a pick may take.
  const choose = (value: string, set: (v: string) => void, label: string, players: readonly AdminBlitzEntrant[]) => (
    <label>
      {label}
      <select className="input-antique" value={value} onChange={(e) => set(e.target.value)}>
        <option value="">choose</option>
        {players.map((e) => (
          <option key={e.id} value={e.id}>
            {e.name}
          </option>
        ))}
      </select>
    </label>
  );
  return (
    <div className="admin-subsection">
      {dialog.element}
      <h3>Rounds</h3>
      <p className="muted">Pair each round, change it by hand, publish it, then record its results.</p>
      {hidden !== null && <Note>{hidden}</Note>}
      <div className="admin-add">
        <button type="button" className="btn-antique" disabled={action.kind === 'none'} onClick={() => void pair()}>
          {action.kind === 'next' ? `Pair ${roundTitle(action.round.number, ed.format)}` : 'Pair'}
        </button>
        {open !== null && open.kind === 'swiss' && (
          <button type="button" className="btn-antique" disabled={decidedOnly(shownOf(open)).length === shownOf(open).length} onClick={() => setShown(open, decidedOnly(shownOf(open)))}>
            Unpair all
          </button>
        )}
        {open !== null && hidden === null && (open.kind === 'swiss' || open.published_at === null) && (
          <button type="button" className="btn-antique" disabled={open.published_at !== null && !changed(open)} onClick={(e) => void save(open, e.currentTarget)}>
            {open.published_at === null ? 'Publish' : 'Update'}
          </button>
        )}
        {open !== null && changed(open) && (
          <button type="button" className="btn-antique" onClick={() => setPending(null)}>
            Discard changes
          </button>
        )}
        {open !== null && canDeleteRound(open) && (
          <span className="with-tip">
            <button type="button" className="btn-antique" onClick={(e) => void remove(open, e.currentTarget)}>
              {open.published_at === null ? 'Delete draft' : 'Delete round'}
            </button>
            <InfoTip label="When to delete a round">
              Removes the round and its pairings, so Pair makes it again from scratch. Use it to re-seed a knockout round
              after a Swiss result is corrected, to change the format once the knockout is paired, or to take a round off
              the site. Only while no match in it has a result.
            </InfoTip>
          </span>
        )}
      </div>
      {action.kind === 'next' && action.round.kind === 'swiss' && (
        <p className="muted round-hint">
          {roundTitle(action.round.number, ed.format)} is paired by {roundLine(...nextPairing(ed.pairing, ed.rounds))} (Settings, Pairing).
        </p>
      )}
      <Notice outcome={shownAt(outcome, 'rounds')} onClose={close} />
      {open !== null && open.kind === 'swiss' && free.length > 0 && (
        <>
          <div className="admin-add">
            {choose(pick.a, (a) => setPick({ ...pick, a }), 'Pair', partnersFor(pick.b === '' ? null : Number(pick.b), free, ed.rounds, open.id))}
            {choose(pick.b, (b) => setPick({ ...pick, b }), 'with', partnersFor(pick.a === '' ? null : Number(pick.a), free, ed.rounds, open.id))}
            <button type="button" className="btn-antique" disabled={!pick.a || !pick.b || pick.a === pick.b} onClick={() => addPair(open)}>
              Pair them
            </button>
          </div>
          <div className="admin-add">
            {choose(pick.bye, (bye) => setPick({ ...pick, bye }), 'Bye to', byeTakers(free, ed.rounds, open.id))}
            <button type="button" className="btn-antique" disabled={!pick.bye} onClick={() => giveBye(open)}>
              Give the bye
            </button>
          </div>
        </>
      )}
      {open !== null && open.kind === 'swiss' && <p className="muted round-hint">To pair everyone again: Unpair all, then Pair.</p>}
      {ed.rounds.length === 0 && <p className="muted">No rounds yet.</p>}
      {newestFirst(ed.rounds).map((r) => (
        <div key={r.id} className="round-block">
          <h3>
            {roundTitle(r.number, ed.format)} · {r.published_at === null ? 'draft' : `published ${formatInstant(r.published_at, zone)}`}
            {r.method !== null && <span className="row-detail">{PAIRING_METHODS[r.method].label}</span>}
            {changed(r) && <span className="row-detail">unsaved changes</span>}
          </h3>
          <p className="season-summary">
            <span className="muted">{roundSummary(shownOf(r))}</span>{' '}
            <button type="button" className="btn-antique" aria-expanded={shown(r)} onClick={() => toggleRound(r.number)}>
              {shown(r) ? 'Hide matches' : 'Show matches'}
            </button>
            {resets.round === r.id && !changed(r) && (
              <>
                {' '}
                <button type="button" className="btn-antique" onClick={(e) => void resetRound(r, e.currentTarget)}>
                  Reset results
                </button>
              </>
            )}
          </p>
          <RoundDeadline at={at} ed={ed} round={r} regions={regions} unsaved={changed(r)} onReload={onReload} say={say} />
          {r.kind === 'knockout' && <RoundBestOf at={at} ed={ed} round={r} onReload={onReload} say={say} />}
          <Notice outcome={shownAt(outcome, `round ${r.id}`)} onClose={close} />
          {shown(r) && (
            <>
              {openSwiss(r) && (
                <>
                  <p className="muted round-counts">
                    {counts.paired} paired · {counts.unpaired} unpaired{counts.skipping > 0 && ` · ${counts.skipping} skipping`}
                  </p>
                  <div className="format-bar round-view">
                    <Segmented<RoundView>
                      label="Show"
                      options={[
                        { value: 'round', label: 'Round' },
                        { value: 'unpaired', label: 'Unpaired' },
                      ]}
                      value={roundView}
                      onChange={setRoundView}
                    />
                  </div>
                </>
              )}
              {listingUnpaired(r) && <UnpairedList round={r.number} players={free} />}
              {!listingUnpaired(r) && shownOf(r).length === 0 && <p className="muted">No matches.</p>}
              {!listingUnpaired(r) && shownOf(r).length > 0 && (
                <AdminTable caption={`Round ${r.number}'s matches`}>
                  <thead>
                    <tr>
                      <SortHeader col="player" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Player
                      </SortHeader>
                      <SortHeader col="rating" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Rating
                      </SortHeader>
                      <SortHeader col="opponent" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Opponent
                      </SortHeader>
                      <SortHeader col="opponentRating" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Rating
                      </SortHeader>
                      <SortHeader col="clocks" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Clocks
                      </SortHeader>
                      <SortHeader col="gap" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Rating gap
                      </SortHeader>
                      <SortHeader col="result" sort={matchSorts[r.id] ?? null} onSort={sortRound(r)}>
                        Result
                      </SortHeader>
                      <th scope="col">
                        <span className="visually-hidden">Actions</span>
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {sortedOf(r).map(({ m, i }) => (
                      <Fragment key={m.id === 0 ? `new-${i}` : m.id}>
                        <tr className={m.repeat ? 'row-error' : ''}>
                          <th scope="row">
                            {seededName(nameOf(m.a), m.a_seed)}
                            {m.third_place && <span className="row-detail">third-place match</span>}
                          </th>
                          <td>{ratingOf(m.a)}</td>
                          <td>{m.b === null ? <em>bye</em> : seededName(nameOf(m.b), m.b_seed)}</td>
                          <td>{m.b === null ? '' : ratingOf(m.b)}</td>
                          <td>{m.b === null ? '' : zoneGapLabel(m.zone_gap_minutes)}</td>
                          <td>
                            {m.rating_gap === null ? '' : Math.round(m.rating_gap)}
                            {m.repeat && <span className="row-detail">met before</span>}
                          </td>
                          <td>
                            {m.best_of === 3 && m.games.length > 0 ? (
                              `Best of 3: ${bestOfScore({ a: nameOf(m.a), b: nameOf(m.b as number), games: m.games })}`
                            ) : m.b !== null && m.result === null ? (
                              <span className="muted">not yet</span>
                            ) : (
                              resultSummary(matchView(m, nameOf))
                            )}
                            {m.best_of === 3 && m.games.length === 0 && <span className="row-detail muted">Best of 3</span>}
                            {m.best_of === 1 && turnOrder(matchView(m, nameOf)) !== '' && <span className="row-detail muted">{turnOrder(matchView(m, nameOf))}</span>}
                            {m.best_of === 3 &&
                              m.games.map((g) => (
                                <span key={g.number} className="row-detail muted">
                                  Game {g.number}: {resultSummary(gameView(m, g, nameOf))}
                                </span>
                              ))}
                            {m.ruling !== '' && <span className="row-detail muted">{m.ruling}</span>}
                            {m.games.map(
                              (g) =>
                                reportNote(m, g, nameOf) !== '' && (
                                  <span key={`note-${g.number}`} className={g.report === 'flagged' ? 'row-detail row-flagged' : 'row-detail muted'}>
                                    {m.best_of === 3 && `Game ${g.number}: `}
                                    {reportNote(m, g, nameOf)}
                                  </span>
                                ),
                            )}
                            {m.proposed_by !== null && <span className="row-detail muted">{nameOf(m.proposed_by)} proposes best of 3</span>}
                          </td>
                          <td className="run-buttons">
                            {m.b !== null && m.id !== 0 && !changed(r) && (
                              <button
                                type="button"
                                className="btn-antique"
                                aria-expanded={recording === m.id}
                                onClick={() => {
                                  setReplacing(null);
                                  setRecording(recording === m.id ? null : m.id);
                                }}
                              >
                                {m.result === null ? 'Record' : 'Correct'}
                              </button>
                            )}
                            {!changed(r) &&
                              m.games
                                .filter((g) => g.report === 'flagged')
                                .map((g) => (
                                  <button key={g.number} type="button" className="btn-antique" onClick={(e) => void keepReport(r, m, g, e.currentTarget)}>
                                    {m.best_of === 3 ? `Keep game ${g.number}` : 'Keep'}
                                  </button>
                                ))}
                            {r.best_of === 3 && m.b !== null && m.id !== 0 && !changed(r) && (
                              <button type="button" className="btn-antique" onClick={() => void setBestOf(r, m, m.best_of === 3 ? 1 : 3)}>
                                {m.best_of === 3 ? 'Make one game' : 'Make best of 3'}
                              </button>
                            )}
                            {resets.matches.includes(m.id) && !changed(r) && (
                              <button type="button" className="btn-antique" onClick={(e) => void resetResult(r, m, e.currentTarget)}>
                                Reset
                              </button>
                            )}
                            {r.id === open?.id && r.kind === 'swiss' && m.result === null && (
                              <button type="button" className="btn-antique" onClick={() => unpair(r, i)}>
                                Unpair
                              </button>
                            )}
                            {r.id === open?.id && replaceableSide(m, r, ed.entrants) !== null && (
                              <button
                                type="button"
                                className="btn-antique"
                                aria-expanded={replacing === m.id}
                                onClick={() => {
                                  setRecording(null);
                                  setReplacing(replacing === m.id ? null : m.id);
                                }}
                              >
                                Replace
                              </button>
                            )}
                          </td>
                        </tr>
                        {recording === m.id && m.b !== null && !changed(r) && (
                          <tr className="form-row">
                            <td colSpan={8}>
                              <ResultForm
                                at={at}
                                round={r}
                                match={m}
                                nameOf={nameOf}
                                regions={regions}
                                zone={resultZone}
                                onZone={setResultZone}
                                onDone={async (message) => {
                                  setRecording(null);
                                  say(succeeded(message, `match ${m.id}`));
                                  await onReload();
                                }}
                                onCancel={() => setRecording(null)}
                              />
                            </td>
                          </tr>
                        )}
                        {replacing === m.id && replaceableSide(m, r, ed.entrants) !== null && (
                          <tr className="form-row">
                            <td colSpan={8}>
                              <ReplaceForm
                                at={at}
                                round={r}
                                match={m}
                                out={replaceableSide(m, r, ed.entrants) as number}
                                ed={ed}
                                nameOf={nameOf}
                                onDone={async (message) => {
                                  setReplacing(null);
                                  say(succeeded(message, `match ${m.id}`));
                                  await onReload();
                                }}
                                onCancel={() => setReplacing(null)}
                              />
                            </td>
                          </tr>
                        )}
                        <NoticeRow outcome={shownAt(outcome, `match ${m.id}`)} columns={8} onClose={close} />
                      </Fragment>
                    ))}
                  </tbody>
                </AdminTable>
              )}
            </>
          )}
        </div>
      ))}
      {canResetEdition(ed) && (
        <div className="admin-subsection">
          <h3>Reset the tournament</h3>
          <p className="muted">
            Starts the edition again from its entrants: every round, result and game goes, every dropped player is in
            again and every skip goes. Entrants and their details, organisers, format, points and thread text stay.
            To undo less, reset a round&apos;s results (latest round only), then delete the round.
          </p>
          <button type="button" className="btn-antique" onClick={(e) => void resetEdition(e.currentTarget)}>
            Reset {ed.name} {ed.edition}
          </button>
          <Notice outcome={shownAt(outcome, 'reset edition')} onClose={close} />
        </div>
      )}
    </div>
  );
}
