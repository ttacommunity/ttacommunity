/** Guided 3-step onboarding card shown on /pulse/ until the player is signed in and CGE-connected. */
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
        Get set up in under a minute so TTA Pulse can match you and launch games directly in the Through the Ages app.
      </p>

      <ol className="pulse-onboarding-steps">
        <li className={`pulse-onboarding-step${step1Done ? ' is-done' : ' is-active'}`}>
          <span className="pulse-step-badge" aria-hidden="true">
            {step1Done ? '✓' : '1'}
          </span>
          <div className="pulse-step-body">
            <strong>
              {onboarding.step === 'sign-in'
                ? 'Sign in & connect your CGE account'
                : onboarding.step === 'connect-cge'
                  ? 'Connect your CGE account'
                  : 'Link your TTA username'}
            </strong>
            <span className="pulse-mode-detail">
              {onboarding.step === 'sign-in'
                ? 'One click signs you in and allows TTA Pulse to create and start your Superblitz games in the TTA app.'
                : onboarding.step === 'connect-cge'
                  ? 'Your site account is signed in, but CGE game-launch permission is still needed so Pulse can put you into games.'
                  : 'Finish linking your Through the Ages username on your account page to join Pulse.'}
            </span>
            <div className="pulse-actions">
              {onboarding.step === 'sign-in' && cgeReady && (
                <a className="btn-antique" href={signInHref(apiUrl, 'cge', '/pulse/')}>
                  Sign in with CGE Account
                </a>
              )}
              {onboarding.step === 'sign-in' && (
                <a className={cgeReady ? 'btn-quiet' : 'btn-antique'} href="/account/?back=/pulse/">
                  {cgeReady ? 'Other sign-in (Discord / Email / Google)' : 'Sign in'}
                </a>
              )}
              {onboarding.step === 'connect-cge' && (
                <a className="btn-antique" href={connectCGEHref(apiUrl, '/pulse/')}>
                  Connect CGE Account
                </a>
              )}
              {onboarding.step === 'link-member' && (
                <a className="btn-antique" href="/account/?back=/pulse/">
                  Link TTA Username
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
            <strong>Choose your game modes &amp; ready-check alert</strong>
            <span className="pulse-mode-detail">
              Pick <em>Preferred</em> and <em>Fallback</em> modes (1v1, 3p, 4p, 2v2) and toggle the repeating ready-check sound in{' '}
              <a href="/account/?back=/pulse/#pulse-options">Queue options</a>.
            </span>
          </div>
        </li>

        <li className="pulse-onboarding-step">
          <span className="pulse-step-badge" aria-hidden="true">
            3
          </span>
          <div className="pulse-step-body">
            <strong>Join a slot &amp; confirm ready</strong>
            <span className="pulse-mode-detail">
              Click <em>Join Next Slot</em>, confirm during the 2-minute ready-check, and your game starts automatically in the TTA app.{' '}
              <a href="/pulse/info/">Read the Rules &amp; Rating Guide</a>.
            </span>
          </div>
        </li>
      </ol>
    </div>
  );
}
