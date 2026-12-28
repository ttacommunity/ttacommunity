/** The account page's notification settings: this device and the player's devices, then what they are told about, by News, and TTA Pulse and blitz. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import Inset from '@ttac/shared/Inset';
import { useState } from 'react';
import PushDevice from './PushDevice';
import MyPushDevices from './MyPushDevices';
import NewsPushOption from './NewsPushOption';
import PulseAlertOptions from './PulseAlertOptions';

/** AccountNotifications shows the settings; the Pulse and blitz ones once the player's sign-in is linked to their TTA username. */
export default function AccountNotifications({ apiUrl, linked }: { apiUrl: string; linked: boolean }) {
  const [switchRound, setSwitchRound] = useState(0);
  const [listRound, setListRound] = useState(0);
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
      <h2>{tr('TTA Pulse and blitz')}</h2>
      <p className="account-muted">{tr("Pulse's ready checks, and for a blitz game this site starts, when your opponent is ready and when the game starts.")}</p>
      {linked ? (
        <PulseAlertOptions apiUrl={apiUrl} />
      ) : (
        <Inset form="line"><Tr text="These show once your sign-in is linked to your TTA username: connect your CGE account in <1>Sign-in &amp; details</1>." parts={[(words) => <a href="#sign-in">{words}</a>]} /></Inset>
      )}
      </section>
    </section>
  );
}
