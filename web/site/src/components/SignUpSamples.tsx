/** The sign-up box on /design, in each state a player sees it in (an edition from CGE's too), with buttons that do nothing. */
import { SignUpPanel } from './SignUpBox';
import Panels from './Panels';
import type { SignUpBox } from '../lib/sign-up';

const nothing = async () => null;
const confirmed = async () => ({ waiting: false });

const SAMPLES: { box: SignUpBox; count: string; closes: string | null; cge?: boolean; key?: string }[] = [
  { box: { kind: 'sign-in' }, count: 'No one has signed up yet.', closes: 'Sign-ups close when round 1 is paired.' },
  { box: { kind: 'enter' }, count: '12 players entered.', closes: 'Sign-ups close on 1 Dec 2026, 18:00 (Australia/Sydney), or when round 1 is paired.' },
  { box: { kind: 'give-name' }, count: '12 players entered, and 1 waiting for their account to be linked.', closes: 'Sign-ups close when round 1 is paired.' },
  { box: { kind: 'connect-cge' }, count: '12 players entered.', closes: 'Sign-ups close when round 1 is paired.' },
  { box: { kind: 'entered', canWithdraw: true }, count: '13 players entered.', closes: 'Sign-ups close at 32 players, or when round 1 is paired. After that, players join the waiting list.' },
  { box: { kind: 'join-list' }, count: '32 players entered, and 2 on the waiting list.', closes: 'Sign-ups are full: players who sign up now join the waiting list, and take a place in turn when one comes free.' },
  { box: { kind: 'waiting', place: 3 }, count: '32 players entered, and 3 on the waiting list.', closes: 'Sign-ups are full: players who sign up now join the waiting list, and take a place in turn when one comes free.' },
  { box: { kind: 'pending', name: 'Newcomer', canWithdraw: true }, count: '12 players entered, and 1 waiting for their account to be linked.', closes: 'Sign-ups close when round 1 is paired.' },
  { box: { kind: 'confirm' }, count: '12 players entered.', closes: 'Sign-ups close when round 1 is paired.', cge: true },
  { box: { kind: 'entered', canWithdraw: true }, count: '13 players entered.', closes: 'Sign-ups close when round 1 is paired.', cge: true, key: 'entered-cge' },
  { box: { kind: 'waiting', place: 2 }, count: '32 players entered, and 2 on the waiting list.', closes: 'Sign-ups close when round 1 is paired.', cge: true, key: 'waiting-cge' },
];

export default function SignUpSamples() {
  return (
    <Panels>
      {SAMPLES.map((s) => (
        <SignUpPanel key={s.key ?? s.box.kind} box={s.box} count={s.count} closes={s.closes} cge={s.cge === true} onEnter={nothing} onConfirm={confirmed}
          onGiveName={nothing} onWithdraw={nothing} players={[]} onSearch={() => undefined} />
      ))}
    </Panels>
  );
}
