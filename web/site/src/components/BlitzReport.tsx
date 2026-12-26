/** The signed-in player's own match in an edition's latest round: where it stands, game by game, and reporting a game, correcting their report, confirming or flagging the opponent's, or agreeing best of 3. Nothing for a visitor or a player with no match there. */
import { tr } from '@ttac/shared/i18n';
import { useCallback, useEffect, useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import { turnOrder } from '@ttac/shared/blitz';
import { gameRecordFrom, type GameForm } from '@ttac/shared/game-form';
import GameCodeField from '@ttac/shared/GameCodeField';
import GameSeatFields from '@ttac/shared/GameSeatFields';
import { todayIn } from '@ttac/shared/time';
import { seemsSignedIn, sharedMe } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import { answerBestOf, BEST_OF_LABELS, bestOfStatus, confirmReport, fetchMyBlitz, flagQuestion, flagReport, formFor, reportGame, reportLines, type BestOfAction, type MyBlitz, type MyBlitzMatch, type ReportLine } from '../lib/blitz-report';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { readyFor, sayReady } from '../lib/blitz-ready';
import GameSeats from './GameSeats';
import GameStateAside from './GameStateAside';
import Panel from './Panel';
import ReadyBar from './ReadyBar';

type Props = { apiUrl: string; slug: string; edition: string; onChanged: () => void; onSeen: (mine: MyBlitz | null) => void };

/** BlitzReport shows the player's match once the api names one, tells the page what the api says to this viewer (null for nobody signed in), and refreshes the page's edition after a change. */
export default function BlitzReport({ apiUrl, slug, edition, onChanged, onSeen }: Props) {
  const dialog = useDialog();
  const [match, setMatch] = useState<MyBlitzMatch | null>(null);
  const [zone, setZone] = useState('Unknown');
  const [form, setForm] = useState<GameForm | null>(null);
  const [number, setNumber] = useState(1);
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const load = useCallback(async () => {
    if (!seemsSignedIn(browserStorage())) {
      onSeen(null);
      return;
    }
    const [me, mine] = await Promise.all([sharedMe(apiUrl), fetchMyBlitz(apiUrl, slug, edition)]);
    if (me !== null) setZone(me.zone);
    setMatch(mine?.match ?? null);
    onSeen(mine);
  }, [apiUrl, slug, edition, onSeen]);
  useEffect(() => {
    load().catch(() => undefined);
  }, [load]);
  const onCGE = match !== null && readyFor(match, Date.now()) !== null;
  useEffect(() => {
    if (!onCGE) return;
    const tick = window.setInterval(() => setNowMs(Date.now()), 1_000);
    const poll = window.setInterval(() => {
      if (!document.hidden) load().catch(() => undefined);
    }, 10_000);
    return () => {
      window.clearInterval(tick);
      window.clearInterval(poll);
    };
  }, [onCGE, load]);
  if (match === null) return null;
  const ready = readyFor(match, nowMs);
  const names = { a: match.a, b: match.b ?? '' };
  const done = async (result: { ok: true } | { ok: false; message: string }, text: string) => {
    setBusy(false);
    if (!result.ok) {
      setSaid({ ok: false, text: result.message });
      return;
    }
    setForm(null);
    setSaid({ ok: true, text });
    await load();
    onChanged();
  };
  const submit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (form === null) return;
    const r = gameRecordFrom(form, { codeRequired: true });
    if (!r.ok) {
      setSaid({ ok: false, text: r.message });
      return;
    }
    setBusy(true);
    await done(await reportGame(apiUrl, slug, edition, match.id, number, r.body), tr('Reported.'));
  };
  const confirm = async (n: number) => {
    setBusy(true);
    await done(await confirmReport(apiUrl, slug, edition, match.id, n), tr('Confirmed.'));
  };
  const flag = async (n: number, opener: HTMLElement) => {
    const reason = await dialog.ask(flagQuestion(match), opener);
    if (reason === null) return;
    setBusy(true);
    await done(await flagReport(apiUrl, slug, edition, match.id, n, reason), tr('Flagged for the organisers.'));
  };
  const saidReady = async () => {
    setBusy(true);
    await done(await sayReady(apiUrl, slug, edition, match.id), tr('Ready confirmed! Stay tuned for your game to launch in the TTA app.'));
  };
  const answer = async (a: BestOfAction) => {
    setBusy(true);
    await done(await answerBestOf(apiUrl, slug, edition, match.id, a), a === 'decline' ? tr('Declined: one game.') : tr('Saved.'));
  };
  const open = (l: ReportLine) => {
    setNumber(l.number);
    setForm(formFor(l.game, zone, todayIn(zone, new Date())));
  };
  const side = (who: 'a' | 'b') =>
    form !== null && (
      <div className="report-row">
        <GameSeatFields form={form} who={who} name={names[who]} onChange={setForm} />
      </div>
    );
  const lines = reportLines(match);
  const oneGame = match.best_of === 1;
  const orderOf = (l: ReportLine) => turnOrder({ a: match.a, b: match.b, result: null, game: l.game, ruled: false });
  const bestOf = bestOfStatus(match);
  const buttons = (l: ReportLine) =>
    form === null &&
    match.cge === null &&
    l.actions.length > 0 && (
      <div className="report-row">
        {l.actions.includes('report') && (
          <button type="button" className="btn-antique" disabled={busy} onClick={() => open(l)}>
            {oneGame ? (l.game === null ? tr('Report result') : tr('Correct report')) : l.game === null ? tr('Report game {number}', { number: l.number }) : tr('Correct game {number}', { number: l.number })}
          </button>
        )}
        {l.actions.includes('confirm') && (
          <button type="button" className="btn-antique" disabled={busy} onClick={() => void confirm(l.number)}>
            {tr('Confirm')}
          </button>
        )}
        {l.actions.includes('flag') && (
          <button type="button" className="btn-antique" disabled={busy} onClick={(e) => void flag(l.number, e.currentTarget)}>
            {tr('Flag as wrong')}
          </button>
        )}
      </div>
    );
  const first = lines[0];
  return (
    <Panel
      id="your-game"
      title={tr('Your game, round {round}', { round: match.round })}
      aside={ready !== null && ready.pill !== null && <GameStateAside state={ready.pill} age={ready.age} />}
    >
      <p className="blitz-intro">
        {match.b === null ? tr('{player}: bye', { player: names[match.me] }) : `${match.a} v ${match.b}`}.{' '}
        {oneGame ? first.text : bestOf}
        {oneGame && orderOf(first) !== '' && ` ${orderOf(first)}.`}
      </p>
      {oneGame && bestOf !== '' && <p className="blitz-intro">{bestOf}</p>}
      {form === null && match.best_of_actions.length > 0 && (
        <div className="report-row">
          {match.best_of_actions.map((a) => (
            <button key={a} type="button" className="btn-antique" disabled={busy} onClick={() => void answer(a)}>
              {BEST_OF_LABELS[a]}
            </button>
          ))}
        </div>
      )}
      {oneGame && buttons(first)}
      {!oneGame &&
        lines
          .filter((l) => l.text !== '')
          .map((l) => (
          <div key={`${l.number}-${l.heading}`} className="report-game">
            <p className="blitz-intro">
              {l.heading !== '' && <strong>{l.heading}: </strong>}
              {l.text}
              {orderOf(l) !== '' && ` ${orderOf(l)}.`}
            </p>
            {buttons(l)}
          </div>
        ))}
      {ready !== null && ready.text !== '' && (
        <ReadyBar onReady={ready.canReady ? () => void saidReady() : undefined} busy={busy}>
          {ready.text}
        </ReadyBar>
      )}
      {ready !== null && ready.seats.length > 0 && <GameSeats seats={ready.seats} />}
      {form !== null && (
        <form className="report-form" onSubmit={(e) => void submit(e)}>
          <div className="report-row">
            <GameCodeField label={tr('Share code')} value={form.share_code} required onChange={(share_code) => setForm({ ...form, share_code })} />
            <label>
              {tr('Finished on')}
              <input className="input-antique" type="date" value={form.finished_on} onChange={(e) => setForm({ ...form, finished_on: e.target.value })} />
            </label>
            <label>
              {tr('Time ({zone})', { zone: zone === 'Unknown' ? 'UTC' : zone })}
              <input className="input-antique" type="time" value={form.finished_time} onChange={(e) => setForm({ ...form, finished_time: e.target.value })} />
            </label>
          </div>
          {side('a')}
          {side('b')}
          <div className="report-row">
            <button type="submit" className="btn-antique" disabled={busy}>
              {tr('Save')}
            </button>
            <button type="button" className="btn-antique" disabled={busy} onClick={() => setForm(null)}>
              {tr('Cancel')}
            </button>
          </div>
        </form>
      )}
      {said !== null && <OutcomeNotice kind={said.ok ? 'done' : 'refused'} text={said.text} onClose={() => setSaid(null)} />}
      {dialog.element}
    </Panel>
  );
}
