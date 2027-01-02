/** How a linked player hears of their blitz games: by email, Discord message and their devices, each saved as it is changed, with what each still needs. */
import { tr } from '@ttac/shared/i18n';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { useEffect, useState } from 'react';
import CheckOption from './CheckOption';
import BlitzRouteTodo from './BlitzRouteTodo';
import type { Me } from '../lib/account';
import { blitzRoutes, fetchMyBlitzNotifications, routeLabel, saveMyBlitzNotifications, type BlitzNotifications, type BlitzRoute } from '../lib/blitz-alerts';
import type { PulseDiscordStatus } from '../lib/pulse';

const HELP: Record<BlitzRoute['route'], () => string> = {
  email: () => tr('To your email sign-in. Each email has a link that turns them off.'),
  discord: () => tr('A direct message from our bot in the official Through the Ages Discord.'),
  push: () => tr('To each phone or computer where Notifications on this device is ticked, above.'),
};

/** BlitzAlertOptions shows the three switches once they are read; discord is the player's standing with the official Discord, null while it is checked. */
export default function BlitzAlertOptions({ apiUrl, me, discord }: { apiUrl: string; me: Me; discord: PulseDiscordStatus | null }) {
  const [saved, setSaved] = useState<BlitzNotifications | null>(null);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  useEffect(() => {
    let live = true;
    fetchMyBlitzNotifications(apiUrl)
      .then((n) => live && setSaved(n))
      .catch((err) => live && setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not load these settings.') }));
    return () => {
      live = false;
    };
  }, [apiUrl]);
  if (saved === null) return <div role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</div>;
  const save = (change: Partial<BlitzNotifications>) => {
    setBusy(true);
    setOutcome(null);
    saveMyBlitzNotifications(apiUrl, change)
      .then((n) => {
        setSaved(n);
        setOutcome({ kind: 'done', text: tr('Saved.') });
      })
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save that.') }))
      .finally(() => setBusy(false));
  };
  const routes = blitzRoutes(me, saved, discord ?? { state: 'unavailable' });
  return (
    <>
      {routes.map((r) => (
        <CheckOption
          key={r.route}
          label={routeLabel(r.route)}
          help={r.todo === null || r.todo === 'turn-on' ? HELP[r.route]() : <BlitzRouteTodo todo={r.todo} />}
          checked={r.on}
          disabled={busy || !r.canTick}
          onChange={(on) => save({ [r.route]: on })}
        />
      ))}
      <div role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</div>
    </>
  );
}
