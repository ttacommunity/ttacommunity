/** Guided 3-step onboarding card shown on /pulse/ until the player is signed in and CGE-connected. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { signInHref } from '../lib/account';
import { connectCGEHref, type PulseOnboardingState } from '../lib/pulse';

interface Props {
  apiUrl: string;
  onboarding: PulseOnboardingState;
  cgeReady: boolean;
}

export default function PulseOnboardingCard({ apiUrl, onboarding, cgeReady }: Props) {
  const step1Done = onboarding.signedIn && onboarding.cgeConnected && onboarding.memberLinked;

  return (
    <div className="pulse-onboarding">
      <p className="pulse-mode-detail">
        {tr('Get set up in under a minute so TTA Pulse can match you and launch games directly in the Through the Ages app.')}
      </p>

      <ol className="pulse-onboarding-steps">
        <li className={`pulse-onboarding-step${step1Done ? ' is-done' : ' is-active'}`}>
          <span className="pulse-step-badge" aria-hidden="true">
            {step1Done ? '✓' : '1'}
          </span>
          <div className="pulse-step-body">
            <strong>
              {onboarding.step === 'sign-in'
                ? tr('Sign in & connect your CGE account')
                : onboarding.step === 'connect-cge'
                  ? tr('Connect your CGE account')
                  : tr('Link your TTA username')}
            </strong>
            <span className="pulse-mode-detail">
              {onboarding.step === 'sign-in'
                ? tr('One click signs you in and allows TTA Pulse to create and start your Superblitz games in the TTA app.')
                : onboarding.step === 'connect-cge'
                  ? tr('Your site account is signed in, but CGE game-launch permission is still needed so Pulse can put you into games.')
                  : tr('Finish linking your Through the Ages username on your account page to join Pulse.')}
            </span>
            <div className="pulse-actions">
              {onboarding.step === 'sign-in' && cgeReady && (
                <a className="btn-antique" href={signInHref(apiUrl, 'cge', '/pulse/')}>
                  {tr('Sign in with CGE Account')}
                </a>
              )}
              {onboarding.step === 'sign-in' && (
                <a className={cgeReady ? 'btn-quiet' : 'btn-antique'} href="/account/?back=/pulse/">
                  {cgeReady ? tr('Other sign-in (Discord / Email / Google)') : tr('Sign in')}
                </a>
              )}
              {onboarding.step === 'connect-cge' && (
                <a className="btn-antique" href={connectCGEHref(apiUrl, '/pulse/')}>
                  {tr('Connect CGE Account')}
                </a>
              )}
              {onboarding.step === 'link-member' && (
                <a className="btn-antique" href="/account/?back=/pulse/">
                  {tr('Link TTA Username')}
                </a>
              )}
            </div>
          </div>
        </li>

        <li className={`pulse-onboarding-step${onboarding.prefsReady ? ' is-done' : ''}`}>
          <span className="pulse-step-badge" aria-hidden="true">
            {onboarding.prefsReady ? '✓' : '2'}
          </span>
          <div className="pulse-step-body">
            <strong>{tr('Choose your game modes & ready-check alert')}</strong>
            <span className="pulse-mode-detail"><Tr text="Pick <1>Preferred</1> and <2>Fallback</2> modes (1v1, 3p, 4p, 2v2) and toggle the repeating ready-check sound in <3>Queue options</3>." parts={[(words) => <em>{words}</em>, (words) => <em>{words}</em>, (words) => <a href="/account/?back=/pulse/#pulse">{words}</a>]} /></span>
          </div>
        </li>

        <li className="pulse-onboarding-step">
          <span className="pulse-step-badge" aria-hidden="true">
            3
          </span>
          <div className="pulse-step-body">
            <strong>{tr('Join a slot & confirm ready')}</strong>
            <span className="pulse-mode-detail"><Tr text="Click <1>Join Next Slot</1>, confirm during the 2-minute ready-check, and your game starts automatically in the TTA app. <2>Read the Rules &amp; Rating Guide</2>." parts={[(words) => <em>{words}</em>, (words) => <a href="/pulse/info/">{words}</a>]} /></span>
          </div>
        </li>
      </ol>
    </div>
  );
}
