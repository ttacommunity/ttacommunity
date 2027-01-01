/** The account page's notification settings: this device and the player's devices, then what they are told about, by News, TTA Pulse and blitz. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import Inset from '@ttac/shared/Inset';
import { useEffect, useState } from 'react';
import PushDevice from './PushDevice';
import MyPushDevices from './MyPushDevices';
import NewsPushOption from './NewsPushOption';
import PulseAlertOptions from './PulseAlertOptions';
import BlitzAlertOptions from './BlitzAlertOptions';
import type { Me } from '../lib/account';
import { BLITZ_ALERTS_COVER } from '../lib/blitz-alerts';
import { fetchMyPulseDiscord, type PulseDiscordStatus } from '../lib/pulse';

/** AccountNotifications shows the settings; the Pulse and blitz ones once the player's sign-in is linked to their TTA username, which both read the player's standing with the official Discord for, once. */
export default function AccountNotifications({ apiUrl, me, linked }: { apiUrl: string; me: Me; linked: boolean }) {
  const [switchRound, setSwitchRound] = useState(0);
  const [listRound, setListRound] = useState(0);
  const [discord, setDiscord] = useState<PulseDiscordStatus | null>(null);
  useEffect(() => {
    if (!linked) return;
    let live = true;
    void fetchMyPulseDiscord(apiUrl).then((s) => live && setDiscord(s));
    return () => {
      live = false;
    };
  }, [apiUrl, linked]);
  const unlinked = (
    <Inset form="line"><Tr text="These show once your sign-in is linked to your TTA username: connect your CGE account in <1>Sign-in &amp; details</1>." parts={[(words) => <a href="#sign-in">{words}</a>]} /></Inset>
  );
  return (
    <section id="account-notifications">
      <section className="account-notice-group">
      <h2>{tr('This device')}</h2>
      <div className="account-device">
        <PushDevice key={switchRound} apiUrl={apiUrl} onChange={() => setListRound((r) => r + 1)} />
      </div>
      <MyPushDevices key={listRound} apiUrl={apiUrl} onRemovedHere={() => setSwitchRound((r) => r + 1)} />
      </section>
      <section className="account-notice-group">
      <h2>{tr('News')}</h2>
      <NewsPushOption apiUrl={apiUrl} />
      </section>
      <section className="account-notice-group">
      <h2>TTA Pulse</h2>
      <p className="account-muted">{tr("Pulse's ready checks.")}</p>
      {linked ? <PulseAlertOptions apiUrl={apiUrl} status={discord} /> : unlinked}
      </section>
      <section className="account-notice-group">
      <h2>{tr('Blitz')}</h2>
      <p className="account-muted">{BLITZ_ALERTS_COVER()}</p>
      {linked ? <BlitzAlertOptions apiUrl={apiUrl} me={me} discord={discord} /> : unlinked}
      </section>
    </section>
  );
}
