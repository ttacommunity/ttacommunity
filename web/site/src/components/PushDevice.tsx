/** This device's one notification switch for the whole site: push where the browser and the site can, else a pop-up while the site is open in a tab. */
import { tr } from '@ttac/shared/i18n';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import CheckOption from './CheckOption';
import InstallSite from './InstallSite';
import useDeviceNotices from './useDeviceNotices';

/** PushDevice shows the switch for the kind of notification this device can have; a browser that shows none gets nothing. */
export default function PushDevice({ apiUrl }: { apiUrl: string }) {
  const d = useDeviceNotices(apiUrl);
  if (d.kind === null) return null;
  if (d.kind === 'none') return <InstallSite />;
  return (
    <>
      <CheckOption
        label={tr('Notifications on this device')}
        help={
          d.kind === 'push'
            ? tr('Lets the site notify this phone or computer, even when the site is closed. What you are told about is chosen where each thing is, such as Ready checks to my devices in your Pulse settings.')
            : tr('This browser can only show them while the site is open in a tab. What you are told about is chosen where each thing is, such as Ready checks to my devices in your Pulse settings.')
        }
        checked={d.on}
        disabled={d.busy}
        onChange={(next) => void d.change(next)}
      />
      {d.on && (
        <button type="button" className="btn-quiet" disabled={d.busy} onClick={d.test}>
          {tr('Test notification')}
        </button>
      )}
      <InstallSite />
      <span role="status">{d.outcome !== null && <OutcomeNotice kind={d.outcome.kind} text={d.outcome.text} onClose={d.clearOutcome} />}</span>
    </>
  );
}
