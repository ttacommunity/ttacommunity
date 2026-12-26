/** How a linked player hears of TTA Pulse ready checks and of their blitz games: a Discord message, their devices, or both, each saved as it is changed. */
import { tr } from '@ttac/shared/i18n';
import { ColumnNote } from '@ttac/shared/Tip';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { useEffect, useState } from 'react';
import CheckOption from './CheckOption';
import './PulsePage.css';
import { TTA_DISCORD } from '../lib/links';
import { discordChoice, fetchMyPulseDiscord, fetchMyPulsePreferences, saveMyPulseAlerts, sendMyPulseTestDiscord, type PulseDiscordStatus } from '../lib/pulse';

const CHECKING_DISCORD = { canTick: false, note: tr('Checking whether ready checks can reach you on Discord…'), link: null } as const;

const DISCORD_NOTE =
  tr("Ready checks come as a direct message from our bot. Discord only delivers it to members of the Through The Ages server who allow messages from its members: in Discord, open the server's menu, then Privacy Settings, and turn on Direct Messages. If the test is refused, that setting is usually why.");

/** PulseAlertOptions shows the two switches once the player's choices are known. */
export default function PulseAlertOptions({ apiUrl }: { apiUrl: string }) {
  const [choices, setChoices] = useState<{ discord: boolean; push: boolean } | null>(null);
  const [status, setStatus] = useState<PulseDiscordStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [cooldown, setCooldown] = useState(0);
  const discord = status === null ? CHECKING_DISCORD : discordChoice(status);

  useEffect(() => {
    let live = true;
    void Promise.all([fetchMyPulsePreferences(apiUrl), fetchMyPulseDiscord(apiUrl)])
      .then(([prefs, s]) => {
        if (!live) return;
        setChoices({ discord: Boolean(prefs?.notify_discord), push: Boolean(prefs?.notify_push) });
        setStatus(s);
      })
      .catch(() => live && setChoices({ discord: false, push: false }));
    return () => {
      live = false;
    };
  }, [apiUrl]);

  useEffect(() => {
    if (cooldown <= 0) return;
    const id = window.setInterval(() => setCooldown((s) => (s > 0 ? s - 1 : 0)), 1000);
    return () => window.clearInterval(id);
  }, [cooldown > 0]);

  if (choices === null) return null;

  const save = (change: { notifyDiscord?: boolean; notifyPush?: boolean }) => {
    setBusy(true);
    setOutcome(null);
    void saveMyPulseAlerts(apiUrl, change)
      .then((saved) => {
        setChoices({ discord: Boolean(saved.notify_discord), push: Boolean(saved.notify_push) });
        setOutcome({ kind: 'done', text: tr('Saved.') });
      })
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save that.') }))
      .finally(() => setBusy(false));
  };

  const test = () => {
    setBusy(true);
    setOutcome(null);
    void sendMyPulseTestDiscord(apiUrl)
      .then(() => {
        setCooldown(30);
        setOutcome({ kind: 'done', text: tr('Test Discord DM sent! Check your Discord messages.') });
      })
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not send test Discord DM.') }))
      .finally(() => setBusy(false));
  };

  return (
    <>
      <div className="pulse-sound-option">
        <CheckOption
          label={tr('Ready checks as a Discord message')}
          help={discord.note}
          checked={choices.discord && discord.canTick}
          disabled={busy || !discord.canTick}
          onChange={(on) => save({ notifyDiscord: on })}
        />
        <ColumnNote note={DISCORD_NOTE} label={tr('About ready checks on Discord')} />
        {discord.link === 'discord' && <a href={TTA_DISCORD}>{tr('Join the TTA Discord')}</a>}
        {discord.link === 'sign-in' && <a href="#sign-in">{tr('Ways in')}</a>}
        {choices.discord && discord.canTick && (
          <button type="button" className="btn-quiet" disabled={busy || cooldown > 0} onClick={test}>
            {cooldown > 0 ? tr('Test Discord DM ({seconds}s)', { seconds: cooldown }) : tr('Test Discord DM')}
          </button>
        )}
      </div>
      <div className="pulse-sound-option">
        <CheckOption
          label={tr('Ready checks to my devices')}
          help={tr('Sends your ready checks to each phone or computer where Notifications on this device is ticked, above. Without this, those devices get no ready checks.')}
          checked={choices.push}
          disabled={busy}
          onChange={(on) => save({ notifyPush: on })}
        />
      </div>
      <div role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</div>
    </>
  );
}
