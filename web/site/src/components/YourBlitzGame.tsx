/** The signed-in player's own match in an edition's latest round: where it stands, game by game, saying they are ready for a game on CGE, agreeing its time and best of 3, and choosing their next opponent in stepladder finals. Nothing for a visitor or a player with no match there. */
import { tr } from '@ttac/shared/i18n';
import { useCallback, useEffect, useState } from 'react';
import { turnOrder } from '@ttac/shared/blitz';
import { seemsSignedIn } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import ChooseOpponent from './ChooseOpponent';
import MatchTime from './MatchTime';
import { shownZone, viewerZone } from '@ttac/shared/time';
import { chooseOpponent, answerBestOf, answerTime, BEST_OF_LABELS, bestOfStatus, fetchMyBlitz, gameLines, markBlitzSeen, type BestOfAction, type GameLine, type MyBlitz, type MyBlitzMatch, type OpponentChoice } from '../lib/your-blitz';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { readyFor, sayReady } from '../lib/blitz-ready';
import GameSeats from './GameSeats';
import GameStateAside from './GameStateAside';
import Panel from './Panel';
import ReadyBar from './ReadyBar';

type Props = {
  apiUrl: string;
  slug: string;
  edition: string;
  /** The edition's entrants, for each player's zone. */
  entrants: readonly { name: string; zone: string }[];
  onChanged: () => void;
  onSeen: (mine: MyBlitz | null) => void;
};

/** YourBlitzGame shows the player's match once the api names one, tells the page what the api says to this viewer (null for nobody signed in), and refreshes the page's edition after a change. */
export default function YourBlitzGame({ apiUrl, slug, edition, entrants, onChanged, onSeen }: Props) {
  const [match, setMatch] = useState<MyBlitzMatch | null>(null);
  const [choice, setChoice] = useState<OpponentChoice | null>(null);
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const load = useCallback(async () => {
    if (!seemsSignedIn(browserStorage())) {
      onSeen(null);
      return;
    }
    const mine = await fetchMyBlitz(apiUrl, slug, edition);
    setMatch(mine?.match ?? null);
    setChoice(mine?.choice ?? null);
    onSeen(mine);
  }, [apiUrl, slug, edition, onSeen]);
  useEffect(() => {
    load().catch(() => undefined);
  }, [load]);
  const shown = match !== null;
  const seen = match !== null || choice !== null;
  useEffect(() => {
    // Shown their game or their choice, the player has seen what they were told of it: the menu stops counting it.
    if (!seen) return;
    markBlitzSeen(apiUrl)
      .then((ok) => ok && window.dispatchEvent(new Event('ttac:blitz-seen')))
      .catch(() => undefined);
  }, [seen, apiUrl]);
  useEffect(() => {
    // The panel arrives after the page loads, so a notice's link to it scrolls there once it is drawn.
    if (shown && window.location.hash === '#your-game') document.getElementById('your-game')?.scrollIntoView();
  }, [shown]);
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
  const done = async (result: { ok: true } | { ok: false; message: string }, text: string) => {
    setBusy(false);
    if (!result.ok) {
      setSaid({ ok: false, text: result.message });
      return;
    }
    setSaid({ ok: true, text });
    await load();
    onChanged();
  };
  const saidReady = async () => {
    setBusy(true);
    await done(await sayReady(apiUrl, slug, edition, match.id), tr('Ready confirmed! Stay tuned for your game to launch in the TTA app.'));
  };
  const answer = async (a: BestOfAction) => {
    setBusy(true);
    await done(await answerBestOf(apiUrl, slug, edition, match.id, a), a === 'decline' ? tr('Declined: one game.') : tr('Saved.'));
  };
  const choose = async (opponent: number) => {
    setBusy(true);
    await done(await chooseOpponent(apiUrl, slug, edition, match.id, opponent), tr('Saved.'));
  };
  const proposeTime = async (startsAt: string, message: string) => {
    setBusy(true);
    await done(await answerTime(apiUrl, slug, edition, match.id, 'propose', startsAt, message), tr('Proposed.'));
  };
  const acceptTime = async (startsAt: string) => {
    setBusy(true);
    await done(await answerTime(apiUrl, slug, edition, match.id, 'accept', startsAt, ''), tr('Agreed. It shows on this page for everyone.'));
  };
  const zoneOf = (name: string | null) => entrants.find((e) => e.name === name)?.zone ?? '';
  const zones = { mine: shownZone(zoneOf(match.me === 'a' ? match.a : match.b), viewerZone()), theirs: zoneOf(match.me === 'a' ? match.b : match.a) };
  const lines = gameLines(match);
  const oneGame = match.best_of === 1;
  const orderOf = (l: GameLine) => turnOrder({ a: match.a, b: match.b, result: null, game: l.game, ruled: false });
  const bestOf = bestOfStatus(match);
  const first = lines[0];
  return (
    <Panel
      id="your-game"
      title={tr('Your game, round {round}', { round: match.round })}
      aside={ready !== null && ready.pill !== null && <GameStateAside state={ready.pill} age={ready.age} />}
    >
      <p className="blitz-intro">
        {match.b === null ? tr('{player}: bye', { player: match.me === 'a' ? match.a : (match.b ?? '') }) : `${match.a} v ${match.b}`}.{' '}
        {oneGame ? first.text : bestOf}
        {oneGame && orderOf(first) !== '' && ` ${orderOf(first)}.`}
      </p>
      {oneGame && bestOf !== '' && <p className="blitz-intro">{bestOf}</p>}
      <MatchTime match={match} zones={zones} busy={busy} onAccept={(at) => void acceptTime(at)} onPropose={(at, message) => void proposeTime(at, message)} />
      {choice !== null && <ChooseOpponent choice={choice} busy={busy} onChoose={(id) => void choose(id)} />}
      {match.best_of_actions.length > 0 && (
        <div className="your-game-row">
          {match.best_of_actions.map((a) => (
            <button key={a} type="button" className="btn-antique" disabled={busy} onClick={() => void answer(a)}>
              {BEST_OF_LABELS[a]}
            </button>
          ))}
        </div>
      )}
      {!oneGame &&
        lines
          .filter((l) => l.text !== '')
          .map((l) => (
            <p key={`${l.number}-${l.heading}`} className="blitz-intro your-game-line">
              {l.heading !== '' && <strong>{l.heading}: </strong>}
              {l.text}
              {orderOf(l) !== '' && ` ${orderOf(l)}.`}
            </p>
          ))}
      {ready !== null && ready.text !== '' && (
        <ReadyBar onReady={ready.canReady ? () => void saidReady() : undefined} busy={busy}>
          {ready.text}
        </ReadyBar>
      )}
      {ready !== null && ready.seats.length > 0 && <GameSeats seats={ready.seats} />}
      {said !== null && <OutcomeNotice kind={said.ok ? 'done' : 'refused'} text={said.text} onClose={() => setSaid(null)} />}
    </Panel>
  );
}
