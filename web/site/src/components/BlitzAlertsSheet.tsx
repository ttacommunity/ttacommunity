/** The sheet a player sees once signed up for a blitz edition: what the blitz alerts are for, where each way to hear stands for them, what to do first, and a link to the settings. */
import { tr } from '@ttac/shared/i18n';
import Sheet from '@ttac/shared/Sheet';
import type { Opener } from '@ttac/shared/modal';
import { useEffect, useRef, useState } from 'react';
import BlitzRouteTodo from './BlitzRouteTodo';
import { sharedMe } from '../lib/account';
import { BLITZ_ALERTS_COVER, blitzRoutes, fetchMyBlitzNotifications, routeLabel, type BlitzRoute } from '../lib/blitz-alerts';
import { fetchMyPulseDiscord } from '../lib/pulse';
import { fetchMyDevices } from '../lib/push';

/** waiting is whether the player joined the waiting list rather than the edition. */
type Props = { apiUrl: string; opener: Opener; waiting: boolean; onClose: () => void };

/** BlitzAlertsSheet reads the player's ways in, switches, standing with the official Discord and devices, and shows where each way stands. */
export default function BlitzAlertsSheet({ apiUrl, opener, waiting, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [routes, setRoutes] = useState<BlitzRoute[] | null>(null);
  useEffect(() => {
    let live = true;
    void Promise.all([sharedMe(apiUrl), fetchMyBlitzNotifications(apiUrl), fetchMyPulseDiscord(apiUrl), fetchMyDevices(apiUrl)])
      .then(([me, saved, discord, devices]) => live && me !== null && setRoutes(blitzRoutes(me, saved, discord, devices?.length ?? 0)))
      .catch(() => live && setRoutes([]));
    return () => {
      live = false;
    };
  }, [apiUrl]);
  return (
    <Sheet
      dialog={dialog}
      id="blitz-alerts"
      title={tr('Hear about your games')}
      opener={opener}
      onClose={onClose}
      actions={
        <>
          <button type="button" className="btn-quiet" onClick={() => dialog.current?.close()}>
            {tr('Later')}
          </button>
          <a className="btn-antique" href="/account/#notifications">
            {tr('Notification settings')}
          </a>
        </>
      }
    >
      <div className="sheet-body">
        <p>{waiting ? tr('You are on the waiting list. Choose how we tell you about your games once you are in: by email, Discord message or on your devices.') : tr('You are signed up. Choose how we tell you about your games: by email, Discord message or on your devices.')}</p>
        <p>{BLITZ_ALERTS_COVER()}</p>
        {routes?.map((r) => (
          <p key={r.route}>
            <strong>{routeLabel(r.route)}</strong>: {r.todo !== null && r.todo !== 'turn-on' ? <BlitzRouteTodo todo={r.todo} /> : r.on ? tr('on.') : tr('off: turn it on in your notification settings.')}
          </p>
        ))}
        {routes !== null && routes.length === 0 && <p>{tr('Choose how you hear of them in your notification settings.')}</p>}
      </div>
    </Sheet>
  );
}
