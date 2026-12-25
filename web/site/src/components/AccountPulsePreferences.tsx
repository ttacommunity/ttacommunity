/** Account page section for saving default TTA Pulse game mode preferences, fixed 2v2 partner and ready-check sound. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { ColumnNote } from '@ttac/shared/Tip';
import { TTA_DISCORD } from '../lib/links';
import Inset from '@ttac/shared/Inset';
import CheckOption from './CheckOption';
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import {
  clearMyPulsePreferences,
  fetchMyPulsePreferences,
  fetchMyPulseQueue,
  discordChoice,
  fetchMyPulseDiscord,
  fetchMyPulseTeams,
  normalizePartners,
  proposePulseTeamName,
  pulseJoinBlockReason,
  respondPulseTeamName,
  saveMyPulsePreferences,
  STAY_QUEUED_HELP,
  saveMyPulseQueue,
  sendMyPulseTestDiscord,
  type MyPulseTeam,
  type PulseDiscordStatus,
  type PulsePreferenceMode,
} from '../lib/pulse';
import {
  isReadySoundEnabled,
  setReadySoundEnabled,
} from '../lib/pulse-sound';
import PulseModePicker from './PulseModePicker';
import PulseSoundOption from './PulseSoundOption';

interface Props {
  apiUrl: string;
  back?: string | null;
}

const CHECKING_DISCORD = { canTick: false, note: tr('Checking whether ready checks can reach you on Discord…'), link: null } as const;

const DISCORD_NOTE =
  tr("Ready checks come as a direct message from our bot. Discord only delivers it to members of the Through The Ages server who allow messages from its members: in Discord, open the server's menu, then Privacy Settings, and turn on Direct Messages. If the test is refused, that setting is usually why.");

export default function AccountPulsePreferences({ apiUrl, back = null }: Props) {
  const [loaded, setLoaded] = useState(false);
  const [hasSaved, setHasSaved] = useState(false);
  const [modes, setModes] = useState<PulsePreferenceMode[]>(['1v1']);
  const [fallbackModes, setFallbackModes] = useState<PulsePreferenceMode[]>([]);
  const [partners, setPartners] = useState<string[]>([]);
  const [teams, setTeams] = useState<MyPulseTeam[]>([]);
  const [renameDrafts, setRenameDrafts] = useState<Record<string, string>>({});
  const [teamBusy, setTeamBusy] = useState<string | null>(null);
  const [autoRequeue, setAutoRequeue] = useState(false);
  const [notifyDiscord, setNotifyDiscord] = useState(false);
  const [notifyPush, setNotifyPush] = useState(false);
  const [discordStatus, setDiscordStatus] = useState<PulseDiscordStatus | null>(null);
  const discord = discordStatus === null ? CHECKING_DISCORD : discordChoice(discordStatus);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [readySound, setReadySound] = useState(() => isReadySoundEnabled());
  const [discordTestCooldown, setDiscordTestCooldown] = useState(0);
  const [discordTestBusy, setDiscordTestBusy] = useState(false);

  useEffect(() => {
    if (discordTestCooldown <= 0) return;
    const id = window.setInterval(() => {
      setDiscordTestCooldown((s) => (s > 0 ? s - 1 : 0));
    }, 1000);
    return () => window.clearInterval(id);
  }, [discordTestCooldown > 0]);

  useEffect(() => {
    let active = true;
    Promise.all([
      fetchMyPulsePreferences(apiUrl),
      fetchMyPulseTeams(apiUrl).catch(() => [] as MyPulseTeam[]),
      fetchMyPulseDiscord(apiUrl),
    ])
      .then(([prefs, myTeams, status]) => {
        if (active) setDiscordStatus(status);
        if (!active) return;
        if (prefs !== null && (prefs.modes.length > 0 || prefs.fallback_modes.length > 0)) {
          setModes(prefs.modes);
          setFallbackModes(prefs.fallback_modes);
          setPartners(normalizePartners(prefs.partners?.length ? prefs.partners : prefs.partner));
          setAutoRequeue(Boolean(prefs.auto_requeue));
          setNotifyDiscord(Boolean(prefs.notify_discord));
          setNotifyPush(Boolean(prefs.notify_push));
          setHasSaved(true);
        }
        setTeams(myTeams);
        setLoaded(true);
      })
      .catch(() => {
        if (active) setLoaded(true);
      });
    return () => {
      active = false;
    };
  }, [apiUrl]);

  const blockReason = pulseJoinBlockReason(modes, fallbackModes, partners);

  const handleSave = async () => {
    if (blockReason !== null) return;
    setBusy(true);
    setOutcome(null);
    try {
      const saved = await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partners, { autoRequeue, notifyDiscord, notifyPush });
      const savedPartners = normalizePartners(saved.partners?.length ? saved.partners : saved.partner);
      setModes(saved.modes);
      setFallbackModes(saved.fallback_modes);
      setPartners(savedPartners);
      setAutoRequeue(Boolean(saved.auto_requeue));
      setNotifyDiscord(Boolean(saved.notify_discord));
      setNotifyPush(Boolean(saved.notify_push));
      setHasSaved(true);

      // If already queued for the upcoming slot, apply the updated options to the live queue entry too.
      const current = await fetchMyPulseQueue(apiUrl).catch(() => null);
      if (current?.kind === 'ok' && current.queue.queued) {
        await saveMyPulseQueue(apiUrl, saved.modes, saved.fallback_modes, savedPartners, Boolean(saved.auto_requeue));
        setOutcome({ kind: 'done', text: tr('TTA Pulse options saved and applied to your active queue.') });
      } else {
        setOutcome({ kind: 'done', text: tr('TTA Pulse options saved.') });
      }
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save Pulse options.') });
    } finally {
      setBusy(false);
    }
  };

  const handleClear = async () => {
    setBusy(true);
    setOutcome(null);
    try {
      await clearMyPulsePreferences(apiUrl);
      setModes(['1v1']);
      setFallbackModes([]);
      setPartners([]);
      setAutoRequeue(false);
      setNotifyDiscord(false);
      setNotifyPush(false);
      setHasSaved(false);
      setOutcome({ kind: 'done', text: tr('Saved TTA Pulse options cleared.') });
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not clear Pulse options.') });
    } finally {
      setBusy(false);
    }
  };

  if (!loaded) return null;

  return (
    <section id="pulse-options" aria-labelledby="account-pulse-heading">
      <h2 id="account-pulse-heading">{tr('TTA Pulse queue options')}</h2>
      <p className="account-muted"><Tr text="Mark modes as <1>Preferred</1> (treated equally) or <2>Fallback</2> (backup if Preferred cannot match). Each mode's note says how it is matched. Click <3>Save &amp; Apply</3> to use them on <4>TTA Pulse</4>." parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>, (words) => <a href="/pulse/">{words}</a>]} /></p>

      <PulseModePicker
        apiUrl={apiUrl}
        modes={modes}
        fallbackModes={fallbackModes}
        partners={partners}
        disabled={busy}
        onChange={({ preferred, fallback }) => {
          setModes(preferred);
          setFallbackModes(fallback);
        }}
        onPartnersChange={setPartners}
      />

      <div className="pulse-sound-option">
        <CheckOption
          label={tr('Stay in queue if no opponent was found')}
          help={STAY_QUEUED_HELP}
          checked={autoRequeue}
          disabled={busy}
          onChange={setAutoRequeue}
        />
      </div>

      <div className="pulse-sound-option">
        <CheckOption
          label={tr('Ready checks as a Discord message')}
          help={discord.note}
          checked={notifyDiscord && discord.canTick}
          disabled={busy || !discord.canTick}
          onChange={setNotifyDiscord}
        />
        <ColumnNote note={DISCORD_NOTE} label={tr('About ready checks on Discord')} />
        {discord.link === 'discord' && <a href={TTA_DISCORD}>{tr('Join the TTA Discord')}</a>}
        {discord.link === 'sign-in' && <a href="#sign-in">{tr('Ways in')}</a>}
        {notifyDiscord && discord.canTick && (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy || discordTestBusy || discordTestCooldown > 0}
            onClick={() => {
              setDiscordTestBusy(true);
              setOutcome(null);
              void sendMyPulseTestDiscord(apiUrl)
                .then(() => {
                  setDiscordTestCooldown(30);
                  setOutcome({ kind: 'done', text: tr('Test Discord DM sent! Check your Discord messages.') });
                })
                .catch((err) => {
                  setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not send test Discord DM.') });
                })
                .finally(() => setDiscordTestBusy(false));
            }}
          >
            {discordTestBusy
              ? tr('Sending…')
              : discordTestCooldown > 0
                ? tr('Test Discord DM ({seconds}s)', { seconds: discordTestCooldown })
                : tr('Test Discord DM')}
          </button>
        )}
      </div>

      <div className="pulse-sound-option">
        <CheckOption
          label={tr('Ready checks to my devices')}
          help={tr("Sends your ready checks to each phone or computer where Notifications on this device is ticked, on your account's Notifications tab. Without this, those devices get no ready checks.")}
          checked={notifyPush}
          disabled={busy}
          onChange={setNotifyPush}
        />
      </div>

      <PulseSoundOption
        enabled={readySound}
        onChange={(on) => {
          setReadySoundEnabled(on);
          setReadySound(on);
        }}
      />


      <div className="pulse-actions">
        <button
          type="button"
          className="btn-antique"
          disabled={busy || blockReason !== null}
          onClick={() => void handleSave()}
        >
          {busy ? tr('Saving…') : tr('Save & Apply')}
        </button>
        {hasSaved && (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            onClick={() => void handleClear()}
          >
            {tr('Reset defaults')}
          </button>
        )}
        {back === '/pulse/' && (
          <a className="btn-quiet" href="/pulse/">
            {tr('Back to TTA Pulse')}
          </a>
        )}
      </div>

      {blockReason !== null && <p className="pulse-mode-detail">{blockReason}</p>}

      <div role="status">
        {outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}
      </div>

      {teams.length > 0 && (
        <div className="pulse-teams-section">
          <h3>{tr('My 2v2 Teams')}</h3>
          <p className="account-muted">
            {tr('Fixed 2v2 pairs are automatically assigned a persistent TTA-themed team name. Either teammate can propose a custom name — it goes live once your partner accepts.')}
          </p>
          <ul className="pulse-teams-list">
            {teams.map((t) => {
              const draft = renameDrafts[t.partner] ?? '';
              const isBusy = teamBusy === t.partner;
              return (
                <li key={t.partner}>
<Inset>
<div className="pulse-team-members">
                  <div className="pulse-team-header">
                    <strong>{t.team_name}</strong>
                    <span className="pulse-mode-detail">{tr('with {partner}', { partner: t.partner })}</span>
                  </div>
                  {t.proposed_name ? (
                    <div className="pulse-team-proposal">
                      <span className="pulse-mode-detail">
                        {t.proposed_by_me
                          ? tr('Waiting for {partner} to accept: "{name}"', { partner: t.partner, name: t.proposed_name })
                          : tr('{partner} proposed renaming to "{name}"', { partner: t.partner, name: t.proposed_name })}
                      </span>
                      <div className="pulse-team-actions">
                        {!t.proposed_by_me && (
                          <button
                            type="button"
                            className="btn-antique btn-compact"
                            disabled={isBusy}
                            onClick={() => {
                              setTeamBusy(t.partner);
                              setOutcome(null);
                              void respondPulseTeamName(apiUrl, t.partner, true)
                                .then((next) => {
                                  setTeams(next);
                                  setOutcome({ kind: 'done', text: tr('Team renamed to "{name}".', { name: t.proposed_name ?? '' }) });
                                })
                                .catch((err) =>
                                  setOutcome({
                                    kind: 'refused',
                                    text: err instanceof Error ? err.message : tr('Could not accept rename.'),
                                  }),
                                )
                                .finally(() => setTeamBusy(null));
                            }}
                          >
                            {tr('Accept')}
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn-quiet btn-compact"
                          disabled={isBusy}
                          onClick={() => {
                            setTeamBusy(t.partner);
                            setOutcome(null);
                            void respondPulseTeamName(apiUrl, t.partner, false)
                              .then((next) => {
                                setTeams(next);
                                setOutcome({
                                  kind: 'done',
                                  text: t.proposed_by_me ? tr('Rename proposal cancelled.') : tr('Rename proposal declined.'),
                                });
                              })
                              .catch((err) =>
                                setOutcome({
                                  kind: 'refused',
                                  text: err instanceof Error ? err.message : tr('Could not update proposal.'),
                                }),
                              )
                              .finally(() => setTeamBusy(null));
                          }}
                        >
                          {t.proposed_by_me ? tr('Cancel') : tr('Decline')}
                        </button>
                      </div>
                    </div>
                  ) : t.rename_locked ? (
                    <span className="pulse-mode-detail">{tr('Custom renaming is locked by moderators for this team.')}</span>
                  ) : (
                    <div className="pulse-team-rename">
                      <input
                        type="text"
                        className="input-antique"
                        maxLength={32}
                        placeholder={tr('Propose new team name (3–32 chars)')}
                        value={draft}
                        onChange={(e) => setRenameDrafts((prev) => ({ ...prev, [t.partner]: e.target.value }))}
                      />
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        disabled={isBusy || draft.trim().length < 3}
                        onClick={() => {
                          setTeamBusy(t.partner);
                          setOutcome(null);
                          void proposePulseTeamName(apiUrl, t.partner, draft.trim())
                            .then((next) => {
                              setTeams(next);
                              setRenameDrafts((prev) => ({ ...prev, [t.partner]: '' }));
                              setOutcome({
                                kind: 'done',
                                text: tr('Proposed "{name}" — waiting for {partner} to accept.', { name: draft.trim(), partner: t.partner }),
                              });
                            })
                            .catch((err) =>
                              setOutcome({
                                kind: 'refused',
                                text: err instanceof Error ? err.message : tr('Could not propose team name.'),
                              }),
                            )
                            .finally(() => setTeamBusy(null));
                        }}
                      >
                        {tr('Propose rename')}
                      </button>
                    </div>
                  )}
                </div>
</Inset>
</li>
              );
            })}
          </ul>
        </div>
      )}
    </section>
  );
}
