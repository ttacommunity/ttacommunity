/** The sign-up box any tournament page places: how many have signed up and when sign-ups close, then signing in, signing up (with a TTA username when the account is not linked) or confirming a place taken on CGE, joining or leaving the waiting list, or withdrawing. It shows itself while sign-ups are not closed, or to a player on the waiting list or whose sign-up waits for a link. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useCallback, useEffect, useRef, useState, type SubmitEvent } from 'react';
import type { Opener } from '@ttac/shared/modal';
import { viewerZone } from '@ttac/shared/time';
import { browserStorage } from '@ttac/shared/storage';
import Note from '@ttac/shared/Note';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { seemsSignedIn, type Done } from '../lib/account';
import { closesLine, confirmPlace, countLine, fetchMySignUp, signUp, signUpBox, withdraw, type MySignUp, type SignUpBox as Box, type SignUps } from '../lib/sign-up';
import Panel from './Panel';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import SignInNote from './SignInNote';
import usePlayerSearch from './usePlayerSearch';
import './SignUpBox.css';

type Props = {
  apiUrl: string;
  /** The tournament it signs up for: its slug and edition. */
  tournament: string;
  season: string;
  signUps: SignUps;
  /** How many have entered so far, and whether round 1 is paired. */
  entered: number;
  paired: boolean;
  /** Called after the player signs up or withdraws, so the page reads the tournament again. */
  onChanged: () => void;
  /** Called once the player has signed up or joined the waiting list with a button, with what takes the focus back (the box's button then) and whether it was the list. */
  onJoined?: (opener: Opener, waiting: boolean) => void;
};

/** SignUpBox reads the viewer's sign-up for the tournament and shows the box for it. */
export default function SignUpBox({ apiUrl, tournament, season, signUps, entered, paired, onChanged, onJoined }: Props) {
  const [mine, setMine] = useState<MySignUp | null | undefined>(undefined);
  const [searching, setSearching] = useState(false);
  const players = usePlayerSearch(apiUrl, searching);
  const load = useCallback(async () => {
    setMine(seemsSignedIn(browserStorage()) ? await fetchMySignUp(apiUrl, tournament, season) : null);
  }, [apiUrl, tournament, season]);
  useEffect(() => {
    load().catch(() => setMine(null));
  }, [load]);
  const after = async (done: Done) => {
    if (!done.ok) return done.message;
    await load();
    onChanged();
    return null;
  };
  return (
    <SignUpPanel
      box={signUpBox(signUps, paired, mine)}
      count={countLine(entered, signUps)}
      closes={closesLine(signUps, viewerZone())}
      cge={signUps.cge}
      onEnter={async () => after(await signUp(apiUrl, tournament, season, null))}
      onConfirm={async () => {
        const done = await confirmPlace(apiUrl, tournament, season);
        const why = await after(done.ok ? { ok: true } : done);
        return why === null && done.ok ? { waiting: done.waiting } : { refused: why ?? '' };
      }}
      onJoined={onJoined}
      onGiveName={async (name) => after(await signUp(apiUrl, tournament, season, name))}
      onWithdraw={async () => after(await withdraw(apiUrl, tournament, season))}
      players={players}
      onSearch={() => setSearching(true)}
    />
  );
}

type PanelProps = {
  box: Box;
  count: string;
  closes: string | null;
  /** Whether the edition takes its players from a CGE tournament, where they join before confirming here. */
  cge: boolean;
  /** Each answers null when done, or why it was refused. */
  onEnter: () => Promise<string | null>;
  /** Confirms a place taken on CGE: entered or on the waiting list, or refused with why. */
  onConfirm: () => Promise<{ waiting: boolean } | { refused: string }>;
  onJoined?: (opener: Opener, waiting: boolean) => void;
  onGiveName: (name: string) => Promise<string | null>;
  onWithdraw: () => Promise<string | null>;
  /** The players the username field suggests, and the call asking for them once someone uses it. */
  players: readonly SearchPlayer[];
  onSearch: () => void;
};

/** SignUpPanel is the box as box says, with what to do in it; the page's SignUpBox gives it the viewer's sign-up. */
export function SignUpPanel({ box, count, closes, cge, onEnter, onConfirm, onJoined, onGiveName, onWithdraw, players, onSearch }: PanelProps) {
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string | null>(null);
  const panel = useRef<HTMLElement>(null);
  if (box.kind === 'hidden') return null;
  const act = async (go: () => Promise<string | null>) => {
    setBusy(true);
    const why = await go();
    setRefused(why);
    setBusy(false);
    return why === null;
  };
  // The button pressed is gone once the player is in, so the focus goes back to the box's button by then.
  const back: Opener = {
    get isConnected() {
      return panel.current?.isConnected === true;
    },
    focus: () => panel.current?.querySelector<HTMLElement>('button')?.focus(),
  };
  const join = async (waiting: boolean) => {
    if (await act(onEnter)) onJoined?.(back, waiting);
  };
  const confirm = async () => {
    setBusy(true);
    const got = await onConfirm();
    setRefused('refused' in got ? got.refused : null);
    setBusy(false);
    if ('waiting' in got) onJoined?.(back, got.waiting);
  };
  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    void act(() => onGiveName(name));
  };
  return (
    <Panel icon="✍️" title={tr('Sign up')} subtitle={count} ref={panel}>
      {closes !== null && <p className="sign-up-closes">{closes}</p>}
      {box.kind === 'sign-in' && <SignInNote lead={tr('Want to play?')} text="<1>Sign in</1> to sign up." />}
      {box.kind === 'connect-cge' && (
        <Note><Tr text="Games are started for your CGE account: connect it on <1>your account page</1> to sign up." parts={[(words) => <a href="/account/#sign-in">{words}</a>]} /></Note>
      )}
      {box.kind === 'enter' && (
        <button type="button" className="btn-antique" disabled={busy} onClick={() => void join(false)}>
          {tr('Sign up')}
        </button>
      )}
      {box.kind === 'confirm' && (
        <>
          <p>{tr('Join this tournament in the TTA app first, then confirm your place here: CGE decides who has a place.')}</p>
          <button type="button" className="btn-antique" disabled={busy} onClick={() => void confirm()}>
            {tr('Confirm place')}
          </button>
        </>
      )}
      {box.kind === 'join-list' && (
        <button type="button" className="btn-antique" disabled={busy} onClick={() => void join(true)}>
          {tr('Join the waiting list')}
        </button>
      )}
      {box.kind === 'give-name' && (
        <form className="sign-up-form" onSubmit={submit}>
          <label htmlFor="sign-up-name">{tr('Your TTA username, as in the app')}</label>
          <div className="sign-up-row">
            <PlayerSearch id="sign-up-name" players={players} value={name} onChange={setName} onFocus={onSearch} />
            <button type="submit" className="btn-antique" disabled={busy}>
              {tr('Sign up')}
            </button>
          </div>
          <Note><Tr text="Your account is not linked to a TTA username yet: connect your CGE account on <1>your account page</1>, and you are entered once it is linked." parts={[(words) => <a href="/account/#sign-in">{words}</a>]} /></Note>
        </form>
      )}
      {box.kind === 'entered' && (
        <>
          <p className="sign-up-row">
            <span>{box.canWithdraw ? tr('You are signed up.') : tr('You are signed up. To withdraw now, ask the organisers.')}</span>
            {box.canWithdraw && (
              <button type="button" className="btn-antique" disabled={busy} onClick={() => void act(onWithdraw)}>
                {tr('Withdraw')}
              </button>
            )}
          </p>
          {cge && box.canWithdraw && <Note>{tr("You can also withdraw by leaving the tournament on CGE's tournaments page: we take you out when we next read CGE, once a day.")}</Note>}
        </>
      )}
      {box.kind === 'waiting' && (
        <p className="sign-up-row">
          <span>
            {cge
              ? tr("You are number {place} on CGE's waiting list. You are entered once CGE gives you a place.", { place: box.place })
              : tr('You are number {place} on the waiting list. You are entered when a place comes free for you.', { place: box.place })}
          </span>
          <button type="button" className="btn-antique" disabled={busy} onClick={() => void act(onWithdraw)}>
            {tr('Leave the waiting list')}
          </button>
        </p>
      )}
      {box.kind === 'pending' && (
        <p className="sign-up-row">
          <span>
            {box.canWithdraw
              ? tr('You signed up as {name}. You are entered once your account is linked: connect your CGE account on your account page.', { name: box.name })
              : tr('Sign-ups have closed. You signed up as {name}, and the organisers decide whether you are entered once your account is linked.', { name: box.name })}
          </span>
          {box.canWithdraw && (
            <button type="button" className="btn-antique" disabled={busy} onClick={() => void act(onWithdraw)}>
              {tr('Withdraw')}
            </button>
          )}
        </p>
      )}
      {refused !== null && <OutcomeNotice kind="refused" text={refused} onClose={() => setRefused(null)} />}
    </Panel>
  );
}
