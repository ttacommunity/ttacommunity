/** The list of a member's devices that get notifications, each removable. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import { formatDate, viewerZone } from '@ttac/shared/time';
import { deviceName, fetchMyDevices, removeMyDevice, unsubscribePush, type MyPushDevice } from '../lib/push';
import './MyPushDevices.css';

interface Props {
  apiUrl: string;
  /** Called after this browser's own device was removed from the list. */
  onRemovedHere: () => void;
}

/** MyPushDevices shows the devices for a linked member, and nothing for anyone else. */
export default function MyPushDevices({ apiUrl, onRemovedHere }: Props) {
  const [devices, setDevices] = useState<MyPushDevice[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: OutcomeKind; text: string } | null>(null);

  useEffect(() => {
    let live = true;
    void fetchMyDevices(apiUrl).then((ds) => live && setDevices(ds));
    return () => {
      live = false;
    };
  }, [apiUrl]);

  if (devices === null) return null;

  const run = (work: () => Promise<void>, done: string) => {
    setBusy(true);
    setOutcome(null);
    void work()
      .then(() => setOutcome({ kind: 'done', text: done }))
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save that.') }))
      .finally(() => setBusy(false));
  };

  const remove = (d: MyPushDevice) =>
    run(async () => {
      await removeMyDevice(apiUrl, d.id);
      if (d.here) {
        await unsubscribePush(apiUrl);
        onRemovedHere();
      }
      setDevices((ds) => (ds ?? []).filter((x) => x.id !== d.id));
    }, tr('The device is removed.'));

  return (
    <section className="my-push-devices" aria-label={tr('Your devices')}>
      <h3>{tr('Your devices')}</h3>
      {devices.length === 0 ? (
        <Inset form="line">{tr('No device of yours gets notifications.')}</Inset>
      ) : (
        <div className="my-push-devices-list">
          {devices.map((d) => (
            <Inset key={d.id} form="row">
              <div>
                <strong>{deviceName(d.service)}</strong> {d.here && <span className="tag">{tr('This device')}</span>}
                <div className="my-push-devices-added">{tr('Added {date}', { date: formatDate(d.added_at, viewerZone()) })}</div>
              </div>
              <button type="button" className="btn-antique btn-compact" disabled={busy} onClick={() => remove(d)}>
                {tr('Remove')}
              </button>
            </Inset>
          ))}
        </div>
      )}
      <span role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</span>
    </section>
  );
}
