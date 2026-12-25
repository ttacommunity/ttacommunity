/** The front page's community feed: recent matches of the chosen tournaments and players, and recent podiums, behind spoiler covers. */
import { RevealButton, SpoilerButton } from './Spoilers';
import Chip from '@ttac/shared/Chip';
import { useEffect, useRef, useState, type MouseEvent } from 'react';
import { currentRun, leaderboard, catalogue, recentPodiums, type Run } from '@ttac/shared/ratings';
import { formatDate, formatDay, viewerZone } from '@ttac/shared/time';
import { podiumCard, seasonName, type PodiumCard } from '../lib/catalogue-view';
import { settled, type Load } from '@ttac/shared/load';
import { tr } from '@ttac/shared/i18n';
import { score } from '@ttac/shared/numbers';
import { browserStorage } from '@ttac/shared/storage';
import { toggledSet } from '@ttac/shared/toggle';
import { seatPlace } from '../lib/home-view';
import { divisionTagClass } from '../lib/divisions';
import { waitingText } from '../lib/waiting';

import {
  DEFAULT_FEED_SETTINGS,
  loadFeedSettings,
  saveFeedSettings,
  withoutPlayer,
  withoutTournament,
  type FeedSettings,
} from '../lib/feed-settings';
import { fetchFeedMatches } from '../lib/feed-data';
import {
  fetchPulseMatches,
  fetchPulseState,
  formatCountdown,
  formatSeatScore,
  slotCountdown,
  slotIsOver,
  type PulseMatch,
  type PulseState,
} from '../lib/pulse';
import FeedOptionsModal from './FeedOptionsModal';
import PlayerLink from './PlayerLink';
import { useLoad } from './useLoad';
import CopyCode from '@ttac/shared/CopyCode';
import Message from './Message';
import Panel from './Panel';
import ViewBar from './ViewBar';
import Inset from '@ttac/shared/Inset';

interface HomeData {
  run: Run;
  recentTournaments: Load<PodiumCard[]>;
}

export default function HomePage({ apiUrl }: { apiUrl: string }) {

  // Feed configuration and match state
  const [feedSettings, setFeedSettings] = useState<FeedSettings>(DEFAULT_FEED_SETTINGS);
  const [optionsOpener, setOptionsOpener] = useState<HTMLElement | null>(null);
  const [optionsOpened, setOptionsOpened] = useState(false);

  // Spoilers state
  const [globalMatchSpoilers, setGlobalMatchSpoilers] = useState(false); // false = hidden, true = revealed
  const [revealedMatchIds, setRevealedMatchIds] = useState<Set<number>>(new Set());

  const [globalTourneySpoilers, setGlobalTourneySpoilers] = useState(false); // false = hidden, true = revealed
  const [revealedTourneyKeys, setRevealedTourneyKeys] = useState<Set<string>>(new Set());

  const [globalPulseSpoilers, setGlobalPulseSpoilers] = useState(false);
  const [revealedPulseIds, setRevealedPulseIds] = useState<Set<number>>(new Set());
  const [pulseNowMs, setPulseNowMs] = useState(() => Date.now());

  useEffect(() => setFeedSettings(loadFeedSettings(browserStorage())), []);

  // The feed is asked for again once its slot starts; the last one stays shown meanwhile.
  const [pulseRound, setPulseRound] = useState(0);
  const loadedFeed = useLoad<{ state: PulseState; matches: PulseMatch[]; offsetMs: number }>(`home-pulse:${pulseRound}`, async () => {
    const [state, matches] = await Promise.all([fetchPulseState(apiUrl), fetchPulseMatches(apiUrl, undefined, 'all', 6)]);
    return { state, matches, offsetMs: Date.parse(state.server_time) - Date.now() };
  });
  const lastFeed = useRef(loadedFeed);
  if (loadedFeed.kind === 'ready') lastFeed.current = loadedFeed;
  const pulseFeed = loadedFeed.kind === 'loading' && lastFeed.current.kind === 'ready' ? lastFeed.current : loadedFeed;
  const pulseServerNow = pulseNowMs + (pulseFeed.kind === 'ready' && Number.isFinite(pulseFeed.data.offsetMs) ? pulseFeed.data.offsetMs : 0);

  const pulseActive = pulseFeed.kind === 'ready' && pulseFeed.data.state.active && pulseFeed.data.state.slot != null;
  useEffect(() => {
    if (!pulseActive) return;
    const id = window.setInterval(() => setPulseNowMs(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [pulseActive]);
  const pulseSlot = pulseFeed.kind === 'ready' ? pulseFeed.data.state.slot : undefined;
  const pulseOver = pulseSlot !== undefined && slotIsOver(pulseSlot, pulseServerNow);
  const pulseAsked = useRef<{ slot: string; at: number } | null>(null);
  useEffect(() => {
    if (!pulseOver || pulseSlot === undefined || loadedFeed.kind !== 'ready') return;
    const asked = pulseAsked.current;
    if (asked !== null && asked.slot === pulseSlot.starts_at && pulseNowMs - asked.at < 30_000) return;
    pulseAsked.current = { slot: pulseSlot.starts_at, at: pulseNowMs };
    setPulseRound((r) => r + 1);
  }, [pulseOver, pulseSlot, loadedFeed.kind, pulseNowMs]);

  const load = useLoad<HomeData>('home', async () => {
    const run = await currentRun(apiUrl);
    return { run, recentTournaments: await settled(recentPodiums(apiUrl, run.run_id).then((p) => p.podiums.map(podiumCard))) };
  });

  // Matches are asked for again whenever the run or the feed settings change.
  const feedRun = load.kind === 'ready' ? load.data.run.run_id : null;
  const feedMatches = useLoad(JSON.stringify([feedRun, feedSettings]), feedRun === null ? null : () => fetchFeedMatches(apiUrl, feedRun, feedSettings, 8));

  const data = load.kind === 'ready' ? load.data : null;
  const waiting = waitingText(load, 'the community feed');

  // The options dialog's tournaments and players are asked for when it first opens, and kept.
  const choosingIn = optionsOpened && data !== null ? data.run.run_id : null;
  const tournaments = useLoad(
    String(choosingIn),
    choosingIn === null ? null : () => catalogue(apiUrl, choosingIn).then((c) => c.tournaments.map((t) => ({ slug: t.slug, name: t.name }))),
  );
  const players = useLoad(
    String(choosingIn),
    choosingIn === null
      ? null
      : () => leaderboard(apiUrl, choosingIn, 'glicko2_daneo', 0).then((b) => b.players.map((r) => ({ name: r.name, country: r.country, title: r.title }))),
  );
  const openOptions = (e: MouseEvent<HTMLButtonElement>) => {
    setOptionsOpened(true);
    setOptionsOpener(e.currentTarget);
  };

  const changeSettings = (next: FeedSettings) => {
    setFeedSettings(next);
    saveFeedSettings(browserStorage(), next);
  };
  const toggleMatchSpoiler = (matchId: number) => setRevealedMatchIds((prev) => toggledSet(prev, matchId));
  const toggleTourneySpoiler = (key: string) => setRevealedTourneyKeys((prev) => toggledSet(prev, key));
  const togglePulseSpoiler = (matchId: number) => setRevealedPulseIds((prev) => toggledSet(prev, matchId));

  return (
    <>
      <Panel id="home-feed" icon="📡" title={tr('Community Pulse & Highlights')} aside={<span className="tag">{tr('Live Updates')}</span>}>

        {data === null ? (
          <Message form="inline">{waiting ?? tr('Loading the latest highlights…')}</Message>
        ) : (
          <div className="home-feed-grid">
            {/* ── Left Column: Recent Matches (Top Contenders & Premier Divisions) ── */}
            <Inset>
              <div className="home-feed-card">
                <div className="feed-card-header">
                  <h3 className="feed-card-title">
                    <span>🎮</span> {tr('Recent Matches')}
                  </h3>
                  <div className="feed-header-actions">
                    <button
                      type="button"
                      className="btn-antique"
                      onClick={openOptions}
                      title={tr('Customize tournaments, divisions, and players in feed')}
                      aria-label={tr('Feed filter options')}
                    >
                      <span>⚙️</span> {tr('Options')}
                    </button>
                    <SpoilerButton shown={globalMatchSpoilers} what="match scores" onToggle={() => setGlobalMatchSpoilers(!globalMatchSpoilers)} />
                  </div>
                </div>
                <p className="feed-card-intro">
                  {tr('Recently finished tournament matches featuring your selected divisions and competitors.')}
                </p>
                <ViewBar
                  chosen={
                    <>
                      {feedSettings.tournaments.map((t, idx) => (
                        <Chip
                          key={`${t.slug}-${t.division || 'all'}-${idx}`}
                          removeLabel={tr('Remove {name} from feed', { name: `${t.name}${t.division ? ` (${t.division})` : ''}` })}
                          onRemove={() => changeSettings(withoutTournament(feedSettings, t.slug, t.division))}
                        >
                          🏛️ {t.name}
                          {t.division ? ` · ${t.division}` : ''}
                        </Chip>
                      ))}
                      {feedSettings.players.map((name) => (
                        <Chip key={name} removeLabel={tr('Remove {name} from feed', { name })} onRemove={() => changeSettings(withoutPlayer(feedSettings, name))}>
                          👤 {name}
                        </Chip>
                      ))}
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        onClick={() => changeSettings(DEFAULT_FEED_SETTINGS)}
                        title={tr('Reset to top divisions of IM, IC, and RL')}
                      >
                        {tr('Reset to Premier')}
                      </button>
                    </>
                  }
                />

                {/* Matches List */}
                <div className="feed-list">
                  {feedMatches.kind !== 'ready' ? (
                    <Message form="inline">{waitingText(feedMatches, 'recent matches')}</Message>
                  ) : feedMatches.data.length === 0 ? (
                    <Message form="inline">
                      {tr('No recent matches found for the chosen filters. Try adjusting your selections with the Options button above.')}
                    </Message>
                  ) : (
                    feedMatches.data.map((m) => {
                      const isRevealed = globalMatchSpoilers || revealedMatchIds.has(m.matchId);
                      const matchScores = m.seats.map((st) => st.score);
                      return (
                        <div key={m.matchId} className="feed-match-item">
                          <div className="match-item-meta">
                            <span className="match-tournament">{m.tournament}</span>
                            {m.division && <span className={divisionTagClass(m.division, m.tournament)}>{m.division}</span>}
                            <span className="tag">{m.playerCount}P</span>
                            <span className="match-date">{m.date}</span>
                            {m.replayCode && (
                              <span className="home-replay">
                                <CopyCode code={m.replayCode} />
                              </span>
                            )}
                          </div>

                          {/* Participants and Scores with Spoiler Protection for Points */}
                          <div className="match-seats-row">
                            <div className="match-seats-content">
                              {m.seats.map((s, idx) => {
                                const place = isRevealed ? seatPlace(s.score, matchScores) : undefined;
                                return (
                                  <span key={s.name} className={place === undefined ? 'match-seat' : `match-seat place-${place}`}>
                                    <PlayerLink name={s.name} place={place} />
                                    <span className={`match-score-badge ${isRevealed ? 'revealed' : 'blurred'}`}>
                                      {isRevealed ? `(${score(s.score)})` : '(???)'}
                                    </span>
                                    {idx < m.seats.length - 1 && <span className="match-sep">{tr('vs')}</span>}
                                  </span>
                                );
                              })}
                            </div>

                            <RevealButton shown={isRevealed} what="scores" onToggle={() => toggleMatchSpoiler(m.matchId)} />
                          </div>
                        </div>
                      );
                    })
                  )}
                </div>

                <div className="feed-card-footer">
                  <a href="/ratings/tournaments/" className="feed-footer-link">
                    {tr('Browse All Matches in Catalogue')} &rarr;
                  </a>
                </div>
              </div>
            </Inset>


            {/* ── Right Column: Recent Tournaments & Champions ── */}
            <Inset>
              <div className="home-feed-card">
                <div className="feed-card-header">
                  <h3 className="feed-card-title">
                    <span>🏆</span> {tr('Recent Tournaments')}
                  </h3>
                  <SpoilerButton shown={globalTourneySpoilers} what="tournament podiums" onToggle={() => setGlobalTourneySpoilers(!globalTourneySpoilers)} />
                </div>
                <p className="feed-card-intro">
                  {tr('Recently concluded premier tournament editions and crowned titleholders.')}
                </p>

                <div className="feed-list">
                  {data.recentTournaments.kind !== 'ready' ? (
                    <Message form="inline">{waitingText(data.recentTournaments, 'the recent tournaments')}</Message>
                  ) : data.recentTournaments.data.length === 0 ? (
                    <Message form="inline">{tr('No recent tournament podiums recorded.')}</Message>
                  ) : (
                    data.recentTournaments.data.map((t) => {
                      const key = `${t.slug}-${t.seasonLabel}`;
                      const isRevealed = globalTourneySpoilers || revealedTourneyKeys.has(key);
                      return (
                        <div key={key} className="feed-tourney-item">
                          <div className="tourney-item-header">
                            <div className="tourney-title-row">
                              <a href={`/ratings/tournaments/?t=${encodeURIComponent(t.slug)}`} className="tourney-link">
                                {t.name}
                              </a>
                              <span className="tag">
                                {seasonName(t.seasonLabel, t.seasonWord)}
                              </span>
                            </div>
                            {t.finished && <span className="tourney-date">{formatDay(t.finished)}</span>}
                          </div>

                          {/* Podium with Spoiler Protection */}
                          <div className="tourney-podium-wrap">
                            {isRevealed ? (
                              <div className="tourney-podium-content revealed">
                                {t.champion && (
                                  <div className="podium-row champion-row">
                                    <span className="podium-icon">🥇</span>
                                    <span className="podium-rank">{tr('Champion:')}</span>
                                    <PlayerLink name={t.champion} place={1} />
                                  </div>
                                )}
                                {t.runnerUp && (
                                  <div className="podium-row">
                                    <span className="podium-icon">🥈</span>
                                    <span className="podium-rank">{tr('Runner-Up:')}</span>
                                    <PlayerLink name={t.runnerUp} />
                                  </div>
                                )}
                                {t.third && (
                                  <div className="podium-row">
                                    <span className="podium-icon">🥉</span>
                                    <span className="podium-rank">{tr('3rd Place:')}</span>
                                    <PlayerLink name={t.third} />
                                  </div>
                                )}
                              </div>
                            ) : (
                              <div
                                className="tourney-podium-content podium-censored-mask"
                                onClick={() => toggleTourneySpoiler(key)}
                                aria-hidden="true"
                                title={tr('Click to reveal podium results')}
                              >
                                <div className="podium-row champion-row">
                                  <span className="podium-icon">🥇</span>
                                  <span className="podium-rank">{tr('Champion:')}</span>
                                  <span className="podium-censored-pill">████████████</span>
                                </div>
                                {t.runnerUp && (
                                  <div className="podium-row">
                                    <span className="podium-icon">🥈</span>
                                    <span className="podium-rank">{tr('Runner-Up:')}</span>
                                    <span className="podium-censored-pill">████████████</span>
                                  </div>
                                )}
                                {t.third && (
                                  <div className="podium-row">
                                    <span className="podium-icon">🥉</span>
                                    <span className="podium-rank">{tr('3rd Place:')}</span>
                                    <span className="podium-censored-pill">████████████</span>
                                  </div>
                                )}
                              </div>
                            )}

                            <RevealButton shown={isRevealed} what="podium" onToggle={() => toggleTourneySpoiler(key)} />
                          </div>
                        </div>
                      );
                    })
                  )}
                </div>

                <div className="feed-card-footer">
                  <a href="/ratings/tournaments/" className="feed-footer-link">
                    {tr('Explore Full Tournament Registry')} &rarr;
                  </a>
                </div>
              </div>
            </Inset>

            {/* ── Third Column: Live TTA Pulse Feed ── */}
            <Inset>
              <div className="home-feed-card">
                <div className="feed-card-header">
                  <h3 className="feed-card-title">
                    <span>⚡</span> {tr('TTA Pulse Feed')}
                  </h3>
                  <SpoilerButton
                    shown={globalPulseSpoilers}
                    what="Pulse match scores"
                    onToggle={() => setGlobalPulseSpoilers(!globalPulseSpoilers)}
                  />
                </div>
                <p className="feed-card-intro">
                  {tr('Live SuperBlitz queue status and recent TTA Pulse matches across 1v1, 3p, 4p, and 2v2.')}
                </p>

                {pulseFeed.kind !== 'ready' ? (
                  <Message form="inline">{waitingText(pulseFeed, 'the TTA Pulse feed')}</Message>
                ) : (
                  <>
                    <Inset>
                      {pulseFeed.data.state.active && pulseFeed.data.state.slot ? (
                        (() => {
                          const slot = pulseFeed.data.state.slot;
                          const cd = slotCountdown(slot, pulseServerNow);
                          return (
                            <div className="pulse-home-status">
                              <div className="pulse-home-status-top">
                                <strong>{pulseFeed.data.state.season?.name ?? tr('Active Season')}</strong>
                                <span className="tag">
                                  {tr(cd.label)}: {formatCountdown(cd.remainingMs)}
                                </span>
                              </div>
                              <div className="pulse-home-status-bottom">
                                <span className="match-date">
                                  {tr('{queued} queued · {ready} ready', { queued: slot.queued_total, ready: slot.ready_total })}
                                </span>
                                <a href="/pulse/" className="btn-antique btn-compact">
                                  {tr('Join Queue')} &rarr;
                                </a>
                              </div>
                            </div>
                          );
                        })()
                      ) : (
                        <div className="pulse-home-status">
                          <strong>{tr('TTA Pulse is between seasons')}</strong>
                          <span className="match-date">{tr('Check the lobby for past season standings and upcoming dates.')}</span>
                        </div>
                      )}
                    </Inset>

                    <div className="feed-list">
                      {pulseFeed.data.matches.length === 0 ? (
                        <Message form="inline">{tr('No TTA Pulse matches played yet. Be the first in the next slot!')}</Message>
                      ) : (
                        pulseFeed.data.matches.map((m) => {
                          const isFinished = m.state === 'finished';
                          const isLive = m.state === 'running' || m.state === 'prepared';
                          const isRevealed = globalPulseSpoilers || revealedPulseIds.has(m.match_id);
                          const when = m.finished_at ?? m.started_at ?? m.created_at;
                          return (
                            <div key={m.match_id} className="feed-match-item">
                              <div className="match-item-meta">
                                <span className="tag">{m.mode}</span>
                                {isLive && <span className="tag tag-special">{tr('Live')}</span>}
                                <span className="match-date">{formatDate(when, viewerZone())}</span>
                                {m.game_code && (
                                  <span className="home-replay">
                                    <CopyCode code={m.game_code} />
                                  </span>
                                )}
                              </div>

                              <div className="match-seats-row">
                                <div className="match-seats-content">
                                  {m.players.map((p, idx) => {
                                    const place =
                                      isFinished && isRevealed && (p.place === 1 || p.place === 2 || p.place === 3)
                                        ? p.place
                                        : undefined;
                                    const scoreText = isFinished ? formatSeatScore(p) : '';
                                    return (
                                      <span
                                        key={p.seat}
                                        className={place === undefined ? 'match-seat' : `match-seat place-${place}`}
                                      >
                                        {m.mode === '2v2' && p.team != null && (
                                          <span className="match-sep">T{p.team}</span>
                                        )}
                                        <PlayerLink name={p.player} place={place} />
                                        {isFinished && (
                                          <span className={`match-score-badge ${isRevealed ? 'revealed' : 'blurred'}`}>
                                            {isRevealed ? scoreText || '(—)' : '(???)'}
                                          </span>
                                        )}
                                        {idx < m.players.length - 1 && <span className="match-sep">{tr('vs')}</span>}
                                      </span>
                                    );
                                  })}
                                </div>

                                {isFinished && (
                                  <RevealButton
                                    shown={isRevealed}
                                    what="scores"
                                    onToggle={() => togglePulseSpoiler(m.match_id)}
                                  />
                                )}
                              </div>
                            </div>
                          );
                        })
                      )}
                    </div>
                  </>
                )}

                <div className="feed-card-footer">
                  <a href="/pulse/" className="feed-footer-link">
                    {tr('Open TTA Pulse Lobby')} &rarr;
                  </a>
                </div>
              </div>
            </Inset>
          </div>
        )}
      </Panel>

      {optionsOpener !== null && data && (
        <FeedOptionsModal
          opener={optionsOpener}
          apiUrl={apiUrl}
          runId={data.run.run_id}
          availableTournaments={tournaments}
          searchPlayers={players}
          settings={feedSettings}
          onSave={changeSettings}
          onClose={() => setOptionsOpener(null)}
        />
      )}
    </>
  );
}
