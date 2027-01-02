/** The TTA Pulse half-hour superblitz lobby: countdown, pool counts, preference-ordered queue and ready-check. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { viewerZone } from '@ttac/shared/time';
import CheckOption from './CheckOption';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import Note from '@ttac/shared/Note';
import Tip from '@ttac/shared/Tip';
import { sharedMe, signInHref, type Me } from '../lib/account';
import {
  confirmPulseReady,
  defaultPulseSeasonSlug,
  dismissLaunchFailureModal,
  dismissSitoutNotice,
  fetchMyPulsePreferences,
  fetchMyPulseQueue,
  fetchPulseMatches,
  fetchPulseSeasons,
  fetchPulseState,
  formatCountdown,
  formatPulseSeasonWindow,
  pulseSeasonOptionLabel,
  pulseSeasonStatus,
  pulseSeasonStatusBadge,
  type PulseSeasonStatus,
  type PulseSeasonInfo,
  isOneAccountRequiredError,
  isTimeoutWarningRequiredError,
  leaveMyPulseQueue,
  matchesAreStale,
  nextLoadOnError,
  needsOneAccountConfirmation,
  needsTimeoutWarningConfirmation,
  readyCheckTag,
  shouldPopUpReadyCheck,
  shouldRefreshLobby,
  shouldShowSitoutNotice,
  sitoutInlineNotice,
  myCurrentMatch,
  mySeatIn,
  myFailedMatch,
  pulseBlockAction,
  pulseCGEBlockMessage,
  pulseFailureNotice,
  pulseLaunchModal,
  slotClock,
  normalizePartners,
  pulseJoinBlockReason,
  pulseOnboardingState,
  pulseQueueStatus,
  saveMyPulsePreferences,
  seasonTerms,
  saveMyPulseQueue,
  slotCountdown,
  STAY_QUEUED_HELP,
  summarizePulseOptions,
  type MyPulsePreferences,
  type MyPulseResult,
  type PulseLaunchModal,
  type PulseMatch,
  type PulsePreferenceMode,
  type PulseState,
} from '../lib/pulse';
import {
  isBrowserNotifEnabled,
  askAboutNotices,
  isReadySoundEnabled,
  markAskedAboutNotices,
  playReadyCheckSound,
  READY_SOUND_REPEAT_MS,
  sendReadyCheckBrowserNotification,
  setReadySoundEnabled,
  shouldPlayReadySound,
  unlockReadySound,
} from '../lib/pulse-sound';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import Panels from './Panels';
import PulseCurrentMatchCard from './PulseCurrentMatchCard';
import PulseLeaderboardPanel from './PulseLeaderboardPanel';
import PulseMatchesPanel from './PulseMatchesPanel';
import type { SearchPlayer } from './PlayerSearch';
import PulseSoundButton from './PulseSoundButton';
import PulseNoticesSheet from './PulseNoticesSheet';
import PulseOnboardingCard from './PulseOnboardingCard';
import PulseSeasonAwards from './PulseSeasonAwards';
import { fetchPulseSeasonAchievements, type PulseSeasonAchievements } from '../lib/pulse-achievements';
import ReadyBar from './ReadyBar';
import PulseQueueBanner from './PulseQueueBanner';
import PulseLaunchFailureSheet from './PulseLaunchFailureSheet';
import PulseOneAccountSheet from './PulseOneAccountSheet';
import PulseSitoutSheet from './PulseSitoutSheet';
import PulseTimeoutWarningSheet from './PulseTimeoutWarningSheet';
import Waiting from './Waiting';
import './PulsePage.css';

interface Props {
  apiUrl: string;
}

function PulseSeasonStatusGlyph({ status }: { status: PulseSeasonStatus }) {
  if (status === 'ongoing') {
    return (
      <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
        <circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeWidth="1.5" opacity="0.45" />
        <circle cx="8" cy="8" r="3.2" fill="currentColor" />
      </svg>
    );
  }
  if (status === 'finished') {
    return (
      <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
        <path d="M3 2v12" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
        <path d="M3.75 2.5h9v6h-9z" fill="none" stroke="currentColor" strokeWidth="1.2" />
        <rect x="4" y="2.75" width="2.8" height="2.75" fill="currentColor" />
        <rect x="9.6" y="2.75" width="2.8" height="2.75" fill="currentColor" />
        <rect x="6.8" y="5.5" width="2.8" height="2.75" fill="currentColor" />
      </svg>
    );
  }
  return (
    <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
      <path d="M4 2.5h8M4 13.5h8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
      <path d="M5 2.5c0 2.6 3 4 3 5.5s-3 2.9-3 5.5M11 2.5c0 2.6-3 4-3 5.5s3 2.9 3 5.5" fill="none" stroke="currentColor" strokeWidth="1.3" strokeLinejoin="round" />
    </svg>
  );
}

export default function PulsePage({ apiUrl }: Props) {
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [state, setState] = useState<PulseState | null>(null);
  const [me, setMe] = useState<Me | null>(null);
  const [myPulse, setMyPulse] = useState<MyPulseResult | null>(null);
  const [recentMatches, setRecentMatches] = useState<PulseMatch[]>([]);
  const [seasons, setSeasons] = useState<PulseSeasonInfo[]>([]);
  const [seasonsLoaded, setSeasonsLoaded] = useState(false);
  const [selectedSeasonSlug, setSelectedSeasonSlug] = useState('');
  const [seasonAwards, setSeasonAwards] = useState<{ slug: string; data: PulseSeasonAchievements | null; loading: boolean; error: string | null }>({
    slug: '',
    data: null,
    loading: false,
    error: null,
  });
  const [knownPlayers, setKnownPlayers] = useState<SearchPlayer[]>([]);
  const mergeKnownPlayers = useCallback((incoming: readonly SearchPlayer[]) => {
    if (incoming.length === 0) return;
    setKnownPlayers((cur) => {
      const byLower = new Map<string, SearchPlayer>();
      for (const p of cur) byLower.set(p.name.toLowerCase(), p);
      let changed = false;
      for (const p of incoming) {
        const key = p.name.toLowerCase();
        if (!key) continue;
        const prev = byLower.get(key);
        if (!prev) {
          byLower.set(key, p);
          changed = true;
        } else if (!prev.country && p.country) {
          byLower.set(key, { ...prev, country: p.country });
          changed = true;
        }
      }
      return changed ? Array.from(byLower.values()) : cur;
    });
  }, []);
  const [clockOffsetMs, setClockOffsetMs] = useState(0);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const [modes, setModes] = useState<PulsePreferenceMode[]>(['1v1']);
  const [fallbackModes, setFallbackModes] = useState<PulsePreferenceMode[]>([]);
  const [partners, setPartners] = useState<string[]>([]);
  const [autoRequeue, setAutoRequeue] = useState(false);
  const [hasSavedPrefs, setHasSavedPrefs] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<{ kind: OutcomeKind; text: string } | null>(null);
  const [readySound, setReadySound] = useState(() => isReadySoundEnabled());
  const [browserNotif] = useState(() => isBrowserNotifEnabled());
  const prefilledDefaults = useRef(false);
  const preferences = useRef<Promise<MyPulsePreferences | null> | null>(null);
  const [devicesWanted, setDevicesWanted] = useState(false);
  const [askFrom, setAskFrom] = useState<HTMLElement | null>(null);
  const [sitoutNotice, setSitoutNotice] = useState<{ count: number; at: string } | null>(null);
  const [launchModal, setLaunchModal] = useState<PulseLaunchModal | null>(null);
  const [askOneAccount, setAskOneAccount] = useState<HTMLElement | null>(null);
  const [askTimeoutWarning, setAskTimeoutWarning] = useState<{ opener: HTMLElement; confirmOneAccount: boolean } | null>(null);
  const joinButton = useRef<HTMLButtonElement>(null);
  const notifiedSlotRef = useRef<string | null>(null);
  const refreshing = useRef(false);
  const refreshAgain = useRef(false);
  const refreshRef = useRef<() => Promise<void>>(async () => undefined);
  const signedOut = useRef(false);
  const lastState = useRef<PulseState | null>(null);
  const waitingRef = useRef({ queued: false, ready: false });
  const sinceMatches = useRef(0);

  const myPreferences = useCallback(() => {
    preferences.current ??= fetchMyPulsePreferences(apiUrl).catch(() => null);
    return preferences.current;
  }, [apiUrl]);

  const refresh = useCallback(async () => {
    if (refreshing.current) {
      refreshAgain.current = true;
      return;
    }
    refreshing.current = true;
    try {
      const [pub, mine] = await Promise.all([
        fetchPulseState(apiUrl),
        signedOut.current ? Promise.resolve<MyPulseResult>({ kind: 'signed-out' }) : fetchMyPulseQueue(apiUrl),
      ]);
      signedOut.current = mine.kind === 'signed-out';
      setState(pub);
      setClockOffsetMs(Date.parse(pub.server_time) - Date.now());
      setMyPulse(mine);
      if (matchesAreStale(lastState.current, pub, sinceMatches.current)) {
        sinceMatches.current = 0;
        const matchList = await fetchPulseMatches(apiUrl, pub.season?.slug).catch(() => null);
        if (matchList !== null) {
          setRecentMatches(matchList);
          mergeKnownPlayers(matchList.flatMap((m) => m.players.map((p) => ({ name: p.player }))));
        }
      }
      sinceMatches.current += 1;
      lastState.current = pub;
      if (mine.kind === 'ok') {
        void myPreferences().then((p) => setDevicesWanted(Boolean(p?.notify_push)));
        const storage = typeof window !== 'undefined' ? window.localStorage : null;
        const nextLaunchModal = pulseLaunchModal(mine.queue, storage);
        if (nextLaunchModal !== null) {
          setLaunchModal(nextLaunchModal);
        } else if (shouldShowSitoutNotice(mine.queue, storage) && mine.queue.last_sitout_at) {
          setSitoutNotice({ count: mine.queue.sitout_priority ?? 1, at: mine.queue.last_sitout_at });
        }
        if (mine.queue.queued) {
          setModes(mine.queue.modes);
          setFallbackModes(mine.queue.fallback_modes);
          setPartners(normalizePartners(mine.queue.partners?.length ? mine.queue.partners : mine.queue.partner));
          setAutoRequeue(Boolean(mine.queue.auto_requeue));
          setHasSavedPrefs(true);
          prefilledDefaults.current = true;
        } else if (!prefilledDefaults.current) {
          prefilledDefaults.current = true;
          const prefs = await myPreferences();
          if (prefs !== null && (prefs.modes.length > 0 || prefs.fallback_modes.length > 0)) {
            setModes(prefs.modes);
            setFallbackModes(prefs.fallback_modes);
            setPartners(normalizePartners(prefs.partners?.length ? prefs.partners : prefs.partner));
            setAutoRequeue(Boolean(prefs.auto_requeue));
            setHasSavedPrefs(true);
          }
        }
      }
      setLoad({ kind: 'ready' });
    } catch (err) {
      const msg = err instanceof Error ? err.message : tr('Unknown error');
      setLoad((cur) => nextLoadOnError(cur, msg));
    } finally {
      refreshing.current = false;
    }
    if (refreshAgain.current) {
      refreshAgain.current = false;
      await refreshRef.current();
    }
  }, [apiUrl, myPreferences, mergeKnownPlayers]);
  refreshRef.current = refresh;

  useEffect(() => {
    sharedMe(apiUrl)
      .then(setMe)
      .catch(() => undefined);
    let active = true;
    fetchPulseSeasons(apiUrl)
      .then((list) => {
        if (!active) return;
        setSeasons(list);
        setSeasonsLoaded(true);
      })
      .catch(() => {
        if (active) setSeasonsLoaded(true);
      });
    return () => {
      active = false;
    };
  }, [apiUrl]);

  useEffect(() => {
    const whenShown = () => {
      if (shouldRefreshLobby({ hidden: document.hidden, ...waitingRef.current })) void refresh();
    };
    whenShown();
    const poll = window.setInterval(whenShown, 15_000);
    const tick = window.setInterval(() => setNowMs(Date.now()), 1_000);
    document.addEventListener('visibilitychange', whenShown);
    return () => {
      window.clearInterval(poll);
      window.clearInterval(tick);
      document.removeEventListener('visibilitychange', whenShown);
    };
  }, [refresh]);

  const countdown = useMemo(() => {
    if (state?.slot === undefined) return null;
    return slotCountdown(state.slot, nowMs + clockOffsetMs);
  }, [state, nowMs, clockOffsetMs]);

  const blockReason = pulseJoinBlockReason(modes, fallbackModes, partners);

  const saveDevicesWanted = async (on: boolean) => {
    const saved = await myPreferences();
    await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partners, {
      autoRequeue,
      notifyDiscord: Boolean(saved?.notify_discord),
      notifyPush: on,
    }).catch(() => null);
    preferences.current = null;
    setDevicesWanted(Boolean((await myPreferences())?.notify_push));
  };

  const handleStay = async (on: boolean) => {
    setAutoRequeue(on);
    setBusy(true);
    setFeedback(null);
    try {
      const saved = await myPreferences();
      await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partners, {
        autoRequeue: on,
        notifyDiscord: Boolean(saved?.notify_discord),
        notifyPush: Boolean(saved?.notify_push),
      });
      preferences.current = null;
      if (isQueued) setMyPulse({ kind: 'ok', queue: await saveMyPulseQueue(apiUrl, modes, fallbackModes, partners, on) });
    } catch (err) {
      setAutoRequeue(!on);
      if (isOneAccountRequiredError(err)) {
        setAskOneAccount(joinButton.current ?? document.body);
        return;
      }
      setFeedback({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save staying in the queue.') });
    } finally {
      setBusy(false);
    }
  };

  const doSave = async (confirmOneAccount: boolean, ackTimeoutWarning = false) => {
    if (readySound) unlockReadySound();
    setBusy(true);
    setFeedback(null);
    try {
      let saved = await saveMyPulseQueue(apiUrl, modes, fallbackModes, partners, autoRequeue, confirmOneAccount, ackTimeoutWarning);
      if (countdown?.phase === 'ready_check' && saved.ready_at == null) {
        saved = await confirmPulseReady(apiUrl);
        setMyPulse({ kind: 'ok', queue: saved });
        setFeedback({ kind: 'done', text: tr('Joined and marked ready! Stay tuned for your game to launch in the TTA app.') });
      } else {
        setMyPulse({ kind: 'ok', queue: saved });
        setFeedback({ kind: 'done', text: tr('Queue preferences saved for the next slot.') });
      }
      if (askAboutNotices() && joinButton.current !== null) {
        markAskedAboutNotices();
        setAskFrom(joinButton.current);
      }
      void refresh();
    } catch (err) {
      if (!confirmOneAccount && isOneAccountRequiredError(err)) {
        setAskOneAccount(joinButton.current ?? document.body);
        return;
      }
      if (!ackTimeoutWarning && isTimeoutWarningRequiredError(err)) {
        setAskTimeoutWarning({ opener: joinButton.current ?? document.body, confirmOneAccount });
        return;
      }
      setFeedback({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save queue preferences.') });
      void refresh();
    } finally {
      setBusy(false);
    }
  };

  const handleSave = () => {
    if (blockReason !== null) return;
    if (needsOneAccountConfirmation(mine)) {
      setAskOneAccount(joinButton.current ?? document.body);
      return;
    }
    if (needsTimeoutWarningConfirmation(mine)) {
      setAskTimeoutWarning({ opener: joinButton.current ?? document.body, confirmOneAccount: false });
      return;
    }
    void doSave(false, false);
  };

  const handleLeave = async () => {
    setBusy(true);
    setFeedback(null);
    try {
      await leaveMyPulseQueue(apiUrl);
      setFeedback({ kind: 'done', text: tr('Left the upcoming slot.') });
      await refresh();
    } catch (err) {
      setFeedback({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not leave the queue.') });
    } finally {
      setBusy(false);
    }
  };

  const handleReady = async () => {
    setBusy(true);
    setFeedback(null);
    try {
      const saved = await confirmPulseReady(apiUrl);
      setMyPulse({ kind: 'ok', queue: saved });
      setFeedback({ kind: 'done', text: tr('Ready confirmed! Stay tuned for your game to launch in the TTA app.') });
      void refresh();
    } catch (err) {
      setFeedback({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not confirm ready.') });
    } finally {
      setBusy(false);
    }
  };

  const finishedCount = useMemo(
    () => recentMatches.filter((m) => m.state === 'finished').length,
    [recentMatches],
  );

  const zone = viewerZone();
  const slotTime = state?.slot ? slotClock(state.slot.starts_at, zone) : '';
  const mine = myPulse?.kind === 'ok' ? myPulse.queue : null;
  const inlineSitout = sitoutNotice === null ? sitoutInlineNotice(mine) : null;
  const currentMatch = myCurrentMatch(mine);
  const failedMatch = myFailedMatch(mine);
  const cgeBlockMessage = pulseCGEBlockMessage(mine?.cge_block_reason);
  const blockAction = pulseBlockAction(mine?.cge_block_reason);
  const needsExpansion = mine?.cge_block_reason === 'expansion_missing' || mine?.cge_block_reason === 'expansion_unchecked';
  const isQueued = myPulse?.kind === 'ok' && myPulse.queue.queued;
  const isReady = isQueued && myPulse.queue.ready_at != null;
  const partnerWaiting = Boolean(
    isQueued &&
      myPulse?.kind === 'ok' &&
      (myPulse.queue.partners?.length || myPulse.queue.partner) &&
      !myPulse.queue.partner_mutual,
  );
  const queueStatus = pulseQueueStatus({
    queued: isQueued,
    ready: isReady,
    phase: countdown?.phase,
    partnerWaiting,
    slotTime,
  });
  waitingRef.current = { queued: isQueued, ready: isReady };
  const onboarding = useMemo(
    () =>
      pulseOnboardingState({
        signedIn: me !== null || myPulse?.kind === 'ok' || myPulse?.kind === 'not-linked',
        cgeReady: me?.cge_ready ?? true,
        hasCGELogin: me?.provider === 'cge' || (me?.logins.some((l) => l.provider === 'cge') ?? false),
        memberLinked: me?.member != null || myPulse?.kind === 'ok',
        hasSavedPrefs,
        queued: isQueued,
      }),
    [me, myPulse, hasSavedPrefs, isQueued],
  );
  const hasPotentialMatch = (state?.slot?.queued_total ?? 0) >= 2;
  const readyAlertActive =
    hasPotentialMatch &&
    shouldPlayReadySound({
      enabled: readySound,
      phase: countdown?.phase,
      queued: isQueued,
      ready: isReady,
    });

  useEffect(() => {
    if (!readyAlertActive) return;
    playReadyCheckSound();
    const id = window.setInterval(() => {
      playReadyCheckSound();
    }, READY_SOUND_REPEAT_MS);
    return () => window.clearInterval(id);
  }, [readyAlertActive]);

  useEffect(() => {
    const slot = state?.slot?.starts_at ?? null;
    const popUp = shouldPopUpReadyCheck({
      potential: hasPotentialMatch,
      wanted: devicesWanted,
      tabOn: browserNotif,
      phase: countdown?.phase,
      queued: isQueued,
      ready: isReady,
      slot,
      shown: notifiedSlotRef.current,
    });
    if (!popUp || slot === null) return;
    notifiedSlotRef.current = slot;
    void sendReadyCheckBrowserNotification(slotTime, readyCheckTag(slot));
  }, [hasPotentialMatch, devicesWanted, browserNotif, countdown?.phase, isQueued, isReady, state?.slot?.starts_at, slotTime]);

  const clockNow = nowMs + clockOffsetMs;
  const activeSeasonSlug = state?.active && state.season ? state.season.slug : '';
  const effectiveSeasonSlug = selectedSeasonSlug || activeSeasonSlug || defaultPulseSeasonSlug(seasons, clockNow);
  const selectedSeason =
    seasons.find((s) => s.slug === effectiveSeasonSlug) ??
    (state?.season && state.season.slug === effectiveSeasonSlug ? state.season : null);
  const selectedStatus = selectedSeason ? pulseSeasonStatus(selectedSeason, clockNow) : null;
  const selectedBadge = selectedStatus ? pulseSeasonStatusBadge(selectedStatus) : null;
  const viewingOngoing = Boolean(
    state?.active && state.season && effectiveSeasonSlug === state.season.slug && selectedStatus === 'ongoing',
  );
  const activeMatchSeason = selectedSeason ?? state?.season ?? null;
  const seasonWindow = selectedSeason ? formatPulseSeasonWindow(selectedSeason, clockNow, zone) : null;

  useEffect(() => {
    if (selectedStatus !== 'finished' || !selectedSeason) return undefined;
    const slug = selectedSeason.slug;
    let active = true;
    setSeasonAwards({ slug, data: null, loading: true, error: null });
    fetchPulseSeasonAchievements(apiUrl, slug)
      .then((data) => {
        if (active) setSeasonAwards({ slug, data, loading: false, error: null });
      })
      .catch((err) => {
        if (!active) return;
        const msg = err instanceof Error ? err.message : tr('Unknown error');
        setSeasonAwards({ slug, data: null, loading: false, error: msg });
      });
    return () => {
      active = false;
    };
  }, [apiUrl, selectedStatus, selectedSeason?.slug]);

  return (
    <>
      <PageHeader
        icon="⚡"
        title="TTA Pulse"
        subtitle={tr('Half-hour Superblitz matchmaking — pick your preferred modes, ready up, and launch straight into Through the Ages.')}
        aside={
          selectedSeason !== null ? (
            <>
              <div className="pulse-header-season-row">
                {selectedStatus !== null && selectedBadge !== null && (
                  <Tip note={selectedBadge.label}>
                    <span
                      className={`pulse-season-status-icon pulse-season-status-icon-${selectedStatus}`}
                      role="img"
                      aria-label={selectedBadge.label}
                    >
                      <PulseSeasonStatusGlyph status={selectedStatus} />
                    </span>
                  </Tip>
                )}
                {seasons.length > 1 ? (
                  <label className="pulse-season-pick">
                    <span className="visually-hidden">{tr('Season')}</span>
                    <select
                      className="input-antique"
                      value={effectiveSeasonSlug}
                      onChange={(e) => setSelectedSeasonSlug(e.target.value)}
                    >
                      {seasons.map((s) => (
                        <option key={s.slug} value={s.slug}>
                          {pulseSeasonOptionLabel(s, clockNow)}
                        </option>
                      ))}
                    </select>
                  </label>
                ) : (
                  <span className="tag">{selectedSeason.name}</span>
                )}
              </div>
              {seasonWindow !== null && (
                <div className="page-header-tag-note">
                  <Tip note={seasonWindow.tooltip}>
                    <span>{seasonWindow.range} · <strong>{seasonWindow.deadline}</strong></span>
                  </Tip>
                </div>
              )}
            </>
          ) : undefined
        }
      />

      <Panels>
        {load.kind !== 'ready' && <Waiting load={load} what="the TTA Pulse lobby" />}

        {load.kind === 'ready' && state !== null && !state.active && selectedSeason === null && (
          <Panel id="pulse-offseason" title={tr('No active Pulse season')} size="reading">
            <Note title={tr('Off-season')}>
              {tr('TTA Pulse is currently between seasons. Check back when the next 3-month season opens.')}
            </Note>
          </Panel>
        )}

        {load.kind === 'ready' && !viewingOngoing && selectedSeason !== null && (
          <Panel
            id="pulse-season-archive"
            icon={selectedStatus === 'upcoming' ? '📅' : '🏁'}
            title={
              selectedStatus === 'upcoming'
                ? tr('{name} has not started yet', { name: selectedSeason.name })
                : tr('{name} has finished', { name: selectedSeason.name })
            }
            aside={
              activeSeasonSlug !== '' ? (
                <button
                  type="button"
                  className="btn-antique"
                  onClick={() => setSelectedSeasonSlug(activeSeasonSlug)}
                >
                  {tr('Go to ongoing season')}
                </button>
              ) : undefined
            }
          >
            <Note title={selectedStatus === 'upcoming' ? tr('Upcoming') : tr('Finished')}>
              {selectedStatus === 'upcoming'
                ? tr('Queueing is not open for this season yet. Check back when it starts.')
                : tr('You are viewing standings and games from a completed season. Queueing is closed, and any games still in progress finish normally and count toward this season.')}
            </Note>
            {selectedStatus === 'finished' && (
              <PulseSeasonAwards
                data={seasonAwards.slug === selectedSeason.slug ? seasonAwards.data : null}
                loading={seasonAwards.slug !== selectedSeason.slug || seasonAwards.loading}
                error={seasonAwards.slug === selectedSeason.slug ? seasonAwards.error : null}
              />
            )}
          </Panel>
        )}

        {load.kind === 'ready' && state !== null && viewingOngoing && state.slot !== undefined && state.season !== undefined && (
          <>
            <Panel
              id="pulse-next-slot"
              icon="⏱"
              title={slotTime === '' ? tr('Next launch') : tr('Next launch: {time} ({zone})', { time: slotTime, zone })}
              subtitle={tr('{season} · Every {minutes} min · No pacts in 2v2', { season: seasonTerms(state.season), minutes: state.season.slot_interval_minutes })}
              aside={
                countdown && (
                  <span className="pill">
                    {countdown.label} {formatCountdown(countdown.remainingMs)}
                  </span>
                )
              }
            >
              <PulseQueueBanner status={queueStatus} slot={state.slot} />
              <section id="pulse-queue" className="pulse-queue" aria-labelledby="pulse-queue-heading">
                <h3 id="pulse-queue-heading">
                  <span aria-hidden="true">🎯</span>{' '}
                  {onboarding.needsOnboarding ? tr('Get Started with TTA Pulse') : isQueued ? tr("You're in the Queue") : tr('Join the Next Slot')}
                </h3>
                {cgeBlockMessage !== null && onboarding.step !== 'connect-cge' && (
                  <Note title={needsExpansion ? tr('Expansion required for this season') : tr('Queue unavailable')}>
                    <p>{cgeBlockMessage}</p>
                    {(blockAction === 'check' || blockAction === 'check-again') && (
                      <a className="btn-antique" href={signInHref(apiUrl, 'cge', '/pulse/')}>
                        {blockAction === 'check' ? tr('Check with CGE') : tr('Check with CGE again')}
                      </a>
                    )}
                    {blockAction === 'reload' && (
                      <button type="button" className="btn-antique" onClick={() => window.location.reload()}>
                        {tr('Reload')}
                      </button>
                    )}
                  </Note>
                )}
                {failedMatch !== null && currentMatch === null && cgeBlockMessage === null && (
                  <Note title={tr('Your last game did not start')}>{pulseFailureNotice(failedMatch)}</Note>
                )}
                <div role="status">
                  {countdown?.phase === 'ready_check' && isQueued && (
                    <ReadyBar onReady={isReady ? undefined : handleReady} busy={busy}>
                      {isReady
                        ? tr('You are locked in for this slot. Your game will start automatically in the TTA app.')
                        : tr('Ready check open: confirm you are at your keyboard before the window closes.')}
                    </ReadyBar>
                  )}
                </div>
              {onboarding.needsOnboarding ? (
                <PulseOnboardingCard apiUrl={apiUrl} onboarding={onboarding} cgeReady={me?.cge_ready ?? true} />
              ) : (
                myPulse?.kind === 'ok' && (
                  <div className="pulse-queue-body">
                    <div className="pulse-queue-controls">
                      <p className="pulse-options-summary">
                        {summarizePulseOptions(modes, fallbackModes, partners)}
                      </p>
                      {!onboarding.prefsReady && (
                        <p className="pulse-mode-detail"><Tr text="First time here? You can customize your modes (1v1, 3p, 4p, 2v2) and ready-check sound in <1>Queue options</1>, or jump straight into 1v1 below." parts={[(words) => <a href="/account/?back=/pulse/#pulse">{words}</a>]} /></p>
                      )}
                      {isQueued && (myPulse.queue.partners?.length || myPulse.queue.partner) && (
                        <p className="pulse-mode-detail">
                          {myPulse.queue.partner_mutual
                            ? tr('Mutual 2v2 partner confirmed in this slot.')
                            : tr('Waiting for a mutual 2v2 partner ({partner}).', { partner: normalizePartners(myPulse.queue.partners?.length ? myPulse.queue.partners : myPulse.queue.partner).join(', ') })}
                        </p>
                      )}

                      <div className="pulse-actions">
                        {!isQueued ? (
                          <button
                            ref={joinButton}
                            type="button"
                            className="btn-antique"
                            disabled={busy || blockReason !== null || cgeBlockMessage !== null || countdown?.phase === 'launching'}
                            onClick={handleSave}
                          >
                            {countdown?.phase === 'ready_check' ? tr('Join & Ready Up') : tr('Join Next Slot')}
                          </button>
                        ) : (
                          <button
                            type="button"
                            className="btn-quiet"
                            disabled={busy || countdown?.phase === 'launching'}
                            onClick={handleLeave}
                          >
                            {tr('Leave Queue')}
                          </button>
                        )}
                        <a className="btn-antique" href="/account/?back=/pulse/#pulse">
                          {tr('Queue options')}
                        </a>
                        <PulseSoundButton enabled={readySound} onChange={setReadySound} />
                      </div>
                      <div className="pulse-sound-option">
                        <CheckOption
                          label={tr('Stay in queue if no opponent was found')}
                          help={STAY_QUEUED_HELP}
                          checked={autoRequeue}
                          disabled={busy || blockReason !== null || cgeBlockMessage !== null}
                          onChange={(on) => void handleStay(on)}
                        />
                      </div>

                      {!isQueued && countdown?.phase === 'launching' && (
                        <p className="pulse-mode-detail">
                          {tr('This slot is launching games now — the next slot opens in a few seconds.')}
                        </p>
                      )}
                      {!isQueued && blockReason !== null && <p className="pulse-mode-detail">{blockReason}</p>}

                      <div role="status">
                        {feedback !== null && <OutcomeNotice kind={feedback.kind} text={feedback.text} onClose={() => setFeedback(null)} />}
                      </div>
                    </div>
                    {inlineSitout !== null && (
                      <div className="pulse-sitout-aside" aria-live="polite">
                        <Note title={inlineSitout.title}>
                          {inlineSitout.body}{' '}
                          <a href="/pulse/faq/#queue-priority">{tr('How priority works')}</a>
                        </Note>
                      </div>
                    )}
                  </div>
                )
              )}
                <p className="pulse-mode-detail">
                  {tr("2v2 rules: pacts are forbidden, and team score is the sum of both teammates' culture (ties draw; a timeout forfeits the team).")}
                </p>
              </section>
            </Panel>
          </>
        )}

        {load.kind === 'ready' && currentMatch !== null && mySeatIn(mine, currentMatch.match_id) !== null && activeMatchSeason !== null && (
          <PulseCurrentMatchCard
            apiUrl={apiUrl}
            match={currentMatch}
            mySeat={mySeatIn(mine, currentMatch.match_id) ?? 0}
            seasonRulesLabel={seasonTerms(activeMatchSeason)}
          />
        )}

        {askOneAccount !== null && (
          <PulseOneAccountSheet
            opener={askOneAccount}
            busy={busy}
            onCancel={() => setAskOneAccount(null)}
            onConfirm={() => {
              const opener = askOneAccount;
              setAskOneAccount(null);
              if (needsTimeoutWarningConfirmation(mine)) {
                setAskTimeoutWarning({ opener, confirmOneAccount: true });
                return;
              }
              void doSave(true, false);
            }}
          />
        )}

        {askTimeoutWarning !== null && (
          <PulseTimeoutWarningSheet
            opener={askTimeoutWarning.opener}
            timeouts={mine?.recent_timeouts ?? 0}
            games={mine?.recent_games ?? 0}
            busy={busy}
            onCancel={() => setAskTimeoutWarning(null)}
            onConfirm={() => {
              const confirmOneAccount = askTimeoutWarning.confirmOneAccount;
              setAskTimeoutWarning(null);
              void doSave(confirmOneAccount, true);
            }}
          />
        )}

        {askFrom !== null && (
          <PulseNoticesSheet
            apiUrl={apiUrl}
            opener={askFrom}
            onClose={() => setAskFrom(null)}
            sound={readySound}
            onSound={(on) => {
              setReadySoundEnabled(on);
              setReadySound(on);
            }}
            devicesWanted={devicesWanted}
            onDevicesWanted={(on) => void saveDevicesWanted(on)}
          />
        )}

        {launchModal !== null && (
          <PulseLaunchFailureSheet
            apiUrl={apiUrl}
            modal={launchModal}
            opener={joinButton.current ?? document.body}
            onClose={() => {
              dismissLaunchFailureModal(launchModal.key, typeof window !== 'undefined' ? window.localStorage : null);
              setLaunchModal(null);
            }}
          />
        )}

        {sitoutNotice !== null && (
          <PulseSitoutSheet
            missedCount={sitoutNotice.count}
            opener={joinButton.current ?? document.body}
            onClose={(dontShowAgain) => {
              dismissSitoutNotice(sitoutNotice.at, dontShowAgain, typeof window !== 'undefined' ? window.localStorage : null);
              setSitoutNotice(null);
            }}
          />
        )}

        <PulseLeaderboardPanel
          apiUrl={apiUrl}
          seasonSlug={effectiveSeasonSlug}
          seasons={seasons}
          refreshKey={viewingOngoing ? finishedCount : 0}
          myPlayerName={me?.member ? me.member.player || me.member.name : null}
          onPlayersChange={mergeKnownPlayers}
        />

        <PulseMatchesPanel
          apiUrl={apiUrl}
          seasonSlug={effectiveSeasonSlug || undefined}
          mine={mine}
          myPlayerName={me?.member ? me.member.player || me.member.name : null}
          sharedMatches={viewingOngoing ? recentMatches : undefined}
          players={knownPlayers}
          finished={selectedStatus === 'finished'}
          waitForSeason={effectiveSeasonSlug === '' && (load.kind === 'loading' || !seasonsLoaded)}
        />
      </Panels>
    </>
  );
}
