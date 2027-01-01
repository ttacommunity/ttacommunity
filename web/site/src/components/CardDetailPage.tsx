/** Individual Leader or Wonder page: artwork, rules text, combo filter, stats, 2P/3P/4P breakdown, and games list. */
import { useEffect, useMemo, useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import { ColumnNote } from '@ttac/shared/Tip';
import { cardDetail, type CardDetail } from '@ttac/shared/ratings';
import FeaturePage from './FeaturePage';
import Panel from './Panel';
import Panels from './Panels';
import ScrollTable from './ScrollTable';
import {
  buildCardDetailHref,
  buildCardsOverviewHref,
  deltaTone,
  eloTone,
  formatCardElo,
  formatCardEloSe,
  formatPctDelta,
  formatScore,
  formatScoreDelta,
  formatWinRate,
  type CardFilterParams,
} from '../lib/card-stats';
import { hasPlayerPage, playerHref } from '../lib/player-view';
import { AGES, cardsFor, skippedCardFor, statCardById, type TtaCard } from '../lib/tta-cards';
import './CardsStatsPage.css';
import './CardDetailPage.css';

type FormatFilter = '' | '2p' | '3p' | '4p' | '4p_ffa' | '2v2';
type TimeFilter = 'all' | 'superblitz' | 'rest';
type TierFilter = '' | 'top_15' | 'top_45' | 'top_100' | 'top_250' | 'top_500' | 'top_1000' | 'below_1000';
type MatchupFilter = '' | 'favorite' | 'even' | 'underdog';

const WIN_DELTA_NOTE =
  "Format-adjusted Win % delta (prevents Simpson's Paradox): each appearance is compared against the baseline win rate for that exact player count (2P vs 2P, 3P vs 3P, 4P vs 4P), then averaged.";
const SCORE_DELTA_NOTE =
  "Format-adjusted normalized score delta (prevents Simpson's Paradox): each appearance is compared against the baseline normalized score for that exact player count, then averaged.";
const GLICKO_DELTA_NOTE =
  'Objective card strength above opponent rating: average of (actual normalized score − expected score) using continuous Glicko-D ratings from before each game.';
const CARD_ELO_NOTE =
  'Jointly adjusted card strength in Elo points (± standard error) from a Glicko-anchored pairwise logistic model controlling for all other cards held by both players, pre-game ratings, and starting seat. Regularized toward 0 Elo for small samples; pool-level only.';

function initialParam(name: string): string {
  if (typeof window === 'undefined') return '';
  return new URLSearchParams(window.location.search).get(name)?.trim() ?? '';
}

function initialFormatParam(): FormatFilter {
  const v = initialParam('format');
  if (v === '2p' || v === '3p' || v === '4p' || v === '4p_ffa' || v === '2v2') return v;
  return '';
}

function initialTimeParam(): TimeFilter {
  const v = initialParam('time');
  if (v === 'superblitz' || v === 'rest') return v;
  return 'all';
}

function initialTierParam(): TierFilter {
  const v = initialParam('tier');
  if (
    v === 'top_15' ||
    v === 'top_45' ||
    v === 'top_100' ||
    v === 'top_250' ||
    v === 'top_500' ||
    v === 'top_1000' ||
    v === 'below_1000'
  ) {
    return v;
  }
  return '';
}

function initialMatchupParam(): MatchupFilter {
  const v = initialParam('matchup');
  if (v === 'favorite' || v === 'even' || v === 'underdog') return v;
  return '';
}

function initialSeatParam(): '' | '1' | '2' | '3' | '4' {
  const v = initialParam('seat');
  if (v === '1' || v === '2' || v === '3' || v === '4') return v;
  return '';
}

function initialRatedParam(): 'all' | 'rated' | 'unrated' {
  const v = initialParam('rated');
  if (v === 'rated' || v === 'unrated') return v;
  return 'all';
}

function initialWithParam(mainId: string): string[] {
  const raw = initialParam('with');
  if (!raw) return [];
  const seen = new Set([mainId]);
  const out: string[] = [];
  for (const part of raw.split(',')) {
    const id = part.trim();
    if (!id || seen.has(id) || !statCardById(id)) continue;
    seen.add(id);
    out.push(id);
  }
  return out;
}

function initialComboCardsParam(): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const push = (raw: string) => {
    for (const part of raw.split(',')) {
      const id = part.trim();
      if (!id || seen.has(id) || !statCardById(id)) continue;
      seen.add(id);
      out.push(id);
    }
  };
  push(initialParam('cards'));
  if (out.length === 0) {
    push(initialParam('card'));
    push(initialParam('with'));
  }
  return out;
}

function initialPageParam(): number {
  const raw = Number(initialParam('page'));
  return Number.isInteger(raw) && raw >= 1 ? raw : 1;
}

function setUrlParam(name: string, value: string) {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  if (value) url.searchParams.set(name, value);
  else url.searchParams.delete(name);
  window.history.replaceState(null, '', url.pathname + url.search + url.hash);
}

export default function CardDetailPage({ apiUrl, card }: { apiUrl: string; card?: TtaCard }) {
  return <FeaturePage apiUrl={apiUrl} feature="game-cards">{(fetchFn) => <CardDetailView apiUrl={apiUrl} fetchFn={fetchFn} card={card} />}</FeaturePage>;
}

function CardDetailView({ apiUrl, fetchFn, card }: { apiUrl: string; fetchFn: typeof fetch; card?: TtaCard }) {
  const isComboMode = card === undefined;
  const [selectedIds, setSelectedIds] = useState<string[]>(() =>
    card ? [card.id, ...initialWithParam(card.id)] : initialComboCardsParam(),
  );
  const [addCardValue, setAddCardValue] = useState('');
  const [playerInput, setPlayerInput] = useState(() => initialParam('player'));
  const [player, setPlayer] = useState(() => initialParam('player'));
  const [format, setFormat] = useState<FormatFilter>(initialFormatParam);
  const [time, setTime] = useState<TimeFilter>(initialTimeParam);
  const [series, setSeries] = useState(() => initialParam('series'));
  const [year, setYear] = useState(() => initialParam('year'));
  const [tier, setTier] = useState<TierFilter>(initialTierParam);
  const [matchup, setMatchup] = useState<MatchupFilter>(initialMatchupParam);
  const [seat, setSeat] = useState<'' | '1' | '2' | '3' | '4'>(initialSeatParam);
  const [rated, setRated] = useState<'all' | 'rated' | 'unrated'>(initialRatedParam);
  const [page, setPage] = useState<number>(initialPageParam);
  const [data, setData] = useState<CardDetail | null>(null);
  const [loading, setLoading] = useState(() => Boolean(card) || initialComboCardsParam().length > 0);
  const [error, setError] = useState<string | null>(null);

  const primaryId = selectedIds[0] ?? '';
  const withIds = useMemo(() => selectedIds.slice(1), [selectedIds]);
  const activeFilters: CardFilterParams = useMemo(
    () => ({ player, format, series, year, tier, matchup, seat, rated, time }),
    [player, format, series, year, tier, matchup, seat, rated, time],
  );

  useEffect(() => {
    if (!primaryId) {
      setData(null);
      setLoading(false);
      setError(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError(null);
    cardDetail(apiUrl, primaryId, {
      with: withIds,
      player: player || undefined,
      format: format || undefined,
      time,
      series: series || undefined,
      year: year ? Number(year) : undefined,
      tier: tier || undefined,
      matchup: matchup || undefined,
      seat: seat ? (Number(seat) as 1 | 2 | 3 | 4) : undefined,
      rated,
      page,
    }, fetchFn)
      .then((res) => {
        if (cancelled) return;
        setData(res);
        setLoading(false);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : 'Failed to load card details');
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, fetchFn, primaryId, withIds, player, format, time, series, year, tier, matchup, seat, rated, page]);

  const resetPage = () => {
    setPage(1);
    setUrlParam('page', '');
  };

  const applySelectedIds = (next: string[]) => {
    setSelectedIds(next);
    if (isComboMode) {
      setUrlParam('cards', next.join(','));
      setUrlParam('card', '');
      setUrlParam('with', '');
    } else {
      setUrlParam('with', next.slice(1).join(','));
    }
    resetPage();
  };

  const addComboCard = (id: string) => {
    if (!id || selectedIds.includes(id)) return;
    applySelectedIds([...selectedIds, id]);
    setAddCardValue('');
  };

  const removeComboCard = (id: string) => {
    if (!isComboMode && card && id === card.id) return;
    applySelectedIds(selectedIds.filter((x) => x !== id));
  };

  const clearCombo = () => {
    applySelectedIds(card ? [card.id] : []);
  };

  const applyPlayer = (next: string) => {
    const trimmed = next.trim();
    setPlayerInput(trimmed);
    setPlayer(trimmed);
    setUrlParam('player', trimmed);
    resetPage();
  };

  const applyFormat = (next: FormatFilter) => {
    setFormat(next);
    setUrlParam('format', next);
    resetPage();
  };

  const applyTime = (next: TimeFilter) => {
    setTime(next);
    setUrlParam('time', next === 'all' ? '' : next);
    resetPage();
  };

  const applySeries = (next: string) => {
    setSeries(next);
    setUrlParam('series', next);
    resetPage();
  };

  const applyYear = (next: string) => {
    setYear(next);
    setUrlParam('year', next);
    resetPage();
  };

  const applyTier = (next: TierFilter) => {
    setTier(next);
    setUrlParam('tier', next);
    resetPage();
  };

  const applyMatchup = (next: MatchupFilter) => {
    setMatchup(next);
    setUrlParam('matchup', next);
    resetPage();
  };

  const applySeat = (next: '' | '1' | '2' | '3' | '4') => {
    setSeat(next);
    setUrlParam('seat', next);
    resetPage();
  };

  const applyRated = (next: 'all' | 'rated' | 'unrated') => {
    setRated(next);
    setUrlParam('rated', next === 'all' ? '' : next);
    resetPage();
  };

  const goPage = (next: number) => {
    setPage(next);
    setUrlParam('page', next > 1 ? String(next) : '');
  };

  const stats = data?.stats;
  const gApps = stats?.glicko_appearances ?? 0;
  const excludedIds = useMemo(() => new Set(selectedIds), [selectedIds]);
  const selectedCards = useMemo(
    () => selectedIds.map((id) => statCardById(id)).filter((c): c is TtaCard => c !== undefined),
    [selectedIds],
  );
  const showLineup = isComboMode ? selectedCards.length > 0 : selectedCards.length > 1;
  const canClear = isComboMode ? selectedCards.length > 0 : selectedCards.length > 1;
  const headingTitle =
    selectedCards.length === 0
      ? 'Card Combos'
      : selectedCards.map((c) => c.name).join(' + ');

  return (
    <Panels>
      <div>
        <a href={buildCardsOverviewHref(activeFilters)} className="cdp-back">
          ← All Card Statistics
        </a>
      </div>

      <section className={`cdp-hero ${showLineup || isComboMode ? 'has-lineup' : ''}`} aria-label={headingTitle}>
        {showLineup ? (
          <div className="cdp-lineup" aria-label="Selected card combination">
            {selectedCards.map((sc, idx) => {
              const isMain = !isComboMode && card?.id === sc.id;
              return (
                <div key={sc.id} className="cdp-lineup-entry">
                  {idx > 0 && <span className="cdp-lineup-plus" aria-hidden="true">+</span>}
                  <article className={`cdp-lineup-card ${isMain ? 'is-main' : ''}`}>
                    {!isMain && (
                      <button
                        type="button"
                        className="cdp-lineup-remove"
                        aria-label={`Remove ${sc.name}`}
                        onClick={() => removeComboCard(sc.id)}
                      >
                        ×
                      </button>
                    )}
                    {isMain ? (
                      <>
                        <div className="cdp-lineup-art-wrap">
                          {sc.image ? (
                            <img src={sc.image} alt={sc.name} className={`cdp-lineup-art ${sc.kind}`} />
                          ) : (
                            <div className="cdp-lineup-skipped" aria-hidden="true">
                              <span className="cdp-skipped-icon">⊘</span>
                              <span>Skipped</span>
                            </div>
                          )}
                        </div>
                        <div className="cdp-lineup-body">
                          <strong className="cdp-lineup-name">{sc.name}</strong>
                          <span className="cdp-lineup-meta">
                            Age {sc.age} · {sc.kind === 'leader' ? 'Leader' : 'Wonder'}
                          </span>
                        </div>
                      </>
                    ) : (
                      <a href={buildCardDetailHref(sc.id, activeFilters)} className="cdp-lineup-link">
                        <div className="cdp-lineup-art-wrap">
                          {sc.image ? (
                            <img src={sc.image} alt={sc.name} className={`cdp-lineup-art ${sc.kind}`} />
                          ) : (
                            <div className="cdp-lineup-skipped" aria-hidden="true">
                              <span className="cdp-skipped-icon">⊘</span>
                              <span>Skipped</span>
                            </div>
                          )}
                        </div>
                        <div className="cdp-lineup-body">
                          <strong className="cdp-lineup-name">{sc.name}</strong>
                          <span className="cdp-lineup-meta">
                            Age {sc.age} · {sc.kind === 'leader' ? 'Leader' : 'Wonder'}
                          </span>
                        </div>
                      </a>
                    )}
                  </article>
                </div>
              );
            })}
          </div>
        ) : card ? (
          <div className="cdp-art-frame">
            {card.image ? (
              <img src={card.image} alt={card.name} className={`cdp-art ${card.kind}`} />
            ) : (
              <div className="cdp-art-skipped" aria-hidden="true">
                <span className="cdp-skipped-icon">⊘</span>
                <span>Skipped</span>
              </div>
            )}
          </div>
        ) : null}
        <div className="cdp-hero-meta">
          <div className="cdp-badges">
            {card ? (
              <>
                <span className="tag">Age {card.age}</span>
                <span className="tag">{card.kind === 'leader' ? 'Leader' : 'Wonder'}</span>
                {card.skipped && <span className="tag">Skipped</span>}
              </>
            ) : (
              <span className="tag">Combo Builder</span>
            )}
            {selectedCards.length > 1 && (
              <span className="tag">Combo ({selectedCards.length} cards)</span>
            )}
          </div>
          <h1 className="cdp-title">{headingTitle}</h1>
          <p className="cdp-desc">
            {card
              ? card.description
              : 'Select one or more leaders and wonders to inspect combined appearances, format-adjusted deltas, Glicko-D strength, and every logged game where the same player held them all.'}
          </p>

          <div className="cdp-combo-bar">
            <div className="cdp-combo-row">
              <span className="cdp-combo-label">
                {card ? 'Played together with (same player):' : 'Cards held by the same player:'}
              </span>
              <select
                className="input-antique"
                aria-label="Add another leader or wonder to filter combination"
                value={addCardValue}
                onChange={(e) => addComboCard(e.target.value)}
              >
                <option value="">+ Add leader or wonder…</option>
                {AGES.map((a) => {
                  const skip = skippedCardFor('leader', a);
                  return (
                    <optgroup key={`L-${a}`} label={`Age ${a} Leaders`}>
                      {skip && !excludedIds.has(skip.id) && (
                        <option key={skip.id} value={skip.id}>{skip.name}</option>
                      )}
                      {cardsFor('leader', a)
                        .filter((c) => !excludedIds.has(c.id))
                        .map((c) => (
                          <option key={c.id} value={c.id}>{c.name}</option>
                        ))}
                    </optgroup>
                  );
                })}
                {AGES.map((a) => {
                  const skip = skippedCardFor('wonder', a);
                  return (
                    <optgroup key={`W-${a}`} label={`Age ${a} Wonders`}>
                      {skip && !excludedIds.has(skip.id) && (
                        <option key={skip.id} value={skip.id}>{skip.name}</option>
                      )}
                      {cardsFor('wonder', a)
                        .filter((c) => !excludedIds.has(c.id))
                        .map((c) => (
                          <option key={c.id} value={c.id}>{c.name}</option>
                        ))}
                    </optgroup>
                  );
                })}
              </select>
              {canClear && (
                <button type="button" className="btn-antique btn-compact" onClick={clearCombo}>
                  Clear combo
                </button>
              )}
            </div>
          </div>
        </div>
      </section>

      <Panel
        id="card-detail-filters"
        title="Filters"
        aside={
          data !== null && (
            <span className="tag">
              {data.logged_games} logged {data.logged_games === 1 ? 'game' : 'games'} in pool
            </span>
          )
        }
      >
        <form
          className="csp-filters"
          onSubmit={(e) => {
            e.preventDefault();
            applyPlayer(playerInput);
          }}
        >
          <label className="csp-field">
            <span>Player</span>
            <div className="csp-player-row">
              <input
                type="search"
                className="input-antique"
                placeholder="All logged players"
                value={playerInput}
                onChange={(e) => setPlayerInput(e.target.value)}
              />
              <button type="submit" className="btn-antique">
                Apply
              </button>
              {player && (
                <button type="button" className="btn-quiet" onClick={() => applyPlayer('')}>
                  Clear
                </button>
              )}
            </div>
          </label>

          <label className="csp-field">
            <span>Format</span>
            <select className="input-antique" value={format} onChange={(e) => applyFormat(e.target.value as FormatFilter)}>
              <option value="">All formats</option>
              <option value="2p">2-Player</option>
              <option value="3p">3-Player</option>
              <option value="4p">4-Player (All)</option>
              <option value="4p_ffa">4-Player FFA</option>
              <option value="2v2">2v2 / Team</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Time Setting</span>
            <select className="input-antique" value={time} onChange={(e) => applyTime(e.target.value as TimeFilter)}>
              <option value="all">All time settings</option>
              <option value="superblitz">Super Blitz</option>
              <option value="rest">Non-Blitz (Rest)</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Skill Tier</span>
            <select className="input-antique" value={tier} onChange={(e) => applyTier(e.target.value as TierFilter)}>
              <option value="">All skill tiers</option>
              {(data?.available_tiers ?? []).map((t) => (
                <option key={t.id} value={t.id}>
                  {t.label}
                </option>
              ))}
            </select>
          </label>

          <label className="csp-field">
            <span>Matchup</span>
            <select className="input-antique" value={matchup} onChange={(e) => applyMatchup(e.target.value as MatchupFilter)}>
              <option value="">All matchups</option>
              <option value="favorite">Favorite (55%+ exp.)</option>
              <option value="even">Even (45–55% exp.)</option>
              <option value="underdog">Underdog (&lt;45% exp.)</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Competition</span>
            <select className="input-antique" value={series} onChange={(e) => applySeries(e.target.value)}>
              <option value="">All competitions</option>
              {(data?.available_series ?? []).map((s) => (
                <option key={s.slug} value={s.slug}>
                  {s.name} ({s.games})
                </option>
              ))}
            </select>
          </label>

          <label className="csp-field">
            <span>Year</span>
            <select className="input-antique" value={year} onChange={(e) => applyYear(e.target.value)}>
              <option value="">All years</option>
              {(data?.available_years ?? []).map((y) => (
                <option key={y} value={String(y)}>
                  {y}
                </option>
              ))}
            </select>
          </label>

          <label className="csp-field">
            <span>Starting Seat</span>
            <select className="input-antique" value={seat} onChange={(e) => applySeat(e.target.value as typeof seat)}>
              <option value="">All seats</option>
              <option value="1">Seat 1</option>
              <option value="2">Seat 2</option>
              <option value="3">Seat 3</option>
              <option value="4">Seat 4</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Game Type</span>
            <select className="input-antique" value={rated} onChange={(e) => applyRated(e.target.value as typeof rated)}>
              <option value="all">Rated &amp; Unrated</option>
              <option value="rated">Rated only</option>
              <option value="unrated">Unrated only</option>
            </select>
          </label>
        </form>
      </Panel>

      <Panel
        id="card-detail-stats"
        title="Performance Summary"
        aside={
          <a href="/ratings/faq/#leaders-wonders" className="csp-faq-link">
            Methodology &amp; FAQ →
          </a>
        }
      >
        {error && <p className="csp-error" role="alert">{error}</p>}
        {stats && (
          <div className="cdp-kpis">
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Appearances</span>
              <span className="cdp-kpi-value">{stats.appearances}</span>
              <span className="cdp-kpi-sub">{stats.wins} wins</span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Win %</span>
              <span className="cdp-kpi-value">{formatWinRate(stats)}</span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Win % Δ <ColumnNote note={WIN_DELTA_NOTE} /></span>
              <span className={`cdp-kpi-value ${deltaTone(stats.win_rate_delta)}`}>
                {formatPctDelta(stats.win_rate_delta)}
              </span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Avg Score</span>
              <span className="cdp-kpi-value">{formatScore(stats)}</span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Score Δ <ColumnNote note={SCORE_DELTA_NOTE} /></span>
              <span className={`cdp-kpi-value ${deltaTone(stats.avg_score_delta)}`}>
                {formatScoreDelta(stats.avg_score_delta)}
              </span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Glicko Δ <ColumnNote note={GLICKO_DELTA_NOTE} /></span>
              <span className={`cdp-kpi-value ${deltaTone(stats.glicko_delta)}`}>
                {formatScoreDelta(stats.glicko_delta)}
              </span>
              <span className="cdp-kpi-sub">{gApps > 0 ? `${gApps} rated` : 'No prior ratings'}</span>
            </div>
            <div className="cdp-kpi">
              <span className="cdp-kpi-label">Card Elo <ColumnNote note={CARD_ELO_NOTE} /></span>
              <span className={`cdp-kpi-value ${eloTone(stats.card_elo, stats.card_elo_se)}`}>
                {formatCardElo(stats.card_elo)}
              </span>
              <span className="cdp-kpi-sub">
                {stats.card_elo !== null && stats.card_elo !== undefined
                  ? `${formatCardEloSe(stats.card_elo_se)} Elo SE`
                  : 'Pool-level only'}
              </span>
            </div>
          </div>
        )}

        <ScrollTable label="Performance breakdown by player count">
          <table className="leaderboard-table data-table">
            <thead>
              <tr>
                <th>Format</th>
                <th>App.</th>
                <th>Wins</th>
                <th>Win %</th>
                <th>Win % Δ <ColumnNote note={WIN_DELTA_NOTE} /></th>
                <th>Avg Score</th>
                <th>Score Δ <ColumnNote note={SCORE_DELTA_NOTE} /></th>
                <th>Glicko Δ <ColumnNote note={GLICKO_DELTA_NOTE} /></th>
              </tr>
            </thead>
            <tbody>
              {(data?.by_format ?? []).map((bf) => (
                <tr key={bf.format}>
                  <td><strong>{bf.format.toUpperCase()}</strong></td>
                  <td>{bf.appearances}</td>
                  <td>{bf.wins}</td>
                  <td>{formatWinRate(bf)}</td>
                  <td>
                    <span className={`csp-delta ${deltaTone(bf.win_rate_delta)}`}>
                      {formatPctDelta(bf.win_rate_delta)}
                    </span>
                  </td>
                  <td><strong>{formatScore(bf)}</strong></td>
                  <td>
                    <span className={`csp-delta ${deltaTone(bf.avg_score_delta)}`}>
                      {formatScoreDelta(bf.avg_score_delta)}
                    </span>
                  </td>
                  <td title={(bf.glicko_appearances ?? 0) > 0 ? `Based on ${bf.glicko_appearances} rated appearances` : 'No prior Glicko-D ratings'}>
                    <strong className={`csp-delta ${deltaTone(bf.glicko_delta)}`}>
                      {formatScoreDelta(bf.glicko_delta)}
                    </strong>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollTable>
      </Panel>

      <Panel
        id="card-detail-games"
        title="Games"
        aside={
          data !== null && (
            <span className="tag">
              {data.games.total} matching {data.games.total === 1 ? 'game' : 'games'}
            </span>
          )
        }
      >
        <ScrollTable label={`Games with ${headingTitle}`}>
          <table className="leaderboard-table data-table">
            <thead>
              <tr>
                <th>Date</th>
                <th>Tournament</th>
                <th>Type</th>
                <th>Holder</th>
                <th>Place</th>
                <th>Glicko Δ</th>
                <th>Table</th>
                <th>Replay</th>
              </tr>
            </thead>
            <tbody>
              {loading && (
                <tr>
                  <td colSpan={8} className="cell-empty">Loading games…</td>
                </tr>
              )}
              {!loading && !primaryId && (
                <tr>
                  <td colSpan={8} className="cell-empty">
                    Add a leader or wonder above to explore card combinations and matching games.
                  </td>
                </tr>
              )}
              {!loading && primaryId && (data?.games.items.length ?? 0) === 0 && (
                <tr>
                  <td colSpan={8} className="cell-empty">
                    {withIds.length > 0
                      ? 'No logged games match this combination and filter set.'
                      : 'No logged games match these filters.'}
                  </td>
                </tr>
              )}
              {!loading &&
                (data?.games.items ?? []).map((g) => (
                  <tr key={`${g.game_id}-${g.holder.seat}`}>
                    <td>{g.date}</td>
                    <td>
                      {g.tournament}
                      {g.superblitz && <span className="cdp-sb-badge">SB</span>}
                    </td>
                    <td>{g.player_count}P{g.rated ? '' : ' · U'}</td>
                    <td>
                      {hasPlayerPage(g.holder.player) ? (
                        <a href={playerHref(g.holder.player)} className="cdp-seat-link">
                          <strong>{g.holder.player}</strong>
                        </a>
                      ) : (
                        <strong>{g.holder.player}</strong>
                      )}
                    </td>
                    <td>
                      <span className={`cdp-place ${g.holder.place === 1 ? 'p1' : ''}`}>
                        #{g.holder.place}
                      </span>
                    </td>
                    <td>
                      <strong className={`csp-delta ${deltaTone(g.holder.glicko_delta)}`}>
                        {formatScoreDelta(g.holder.glicko_delta)}
                      </strong>
                    </td>
                    <td>
                      <div className="cdp-seats">
                        {g.seats.map((s) => {
                          const isHolder = s.seat === g.holder.seat;
                          return (
                            <span key={s.seat} className={`cdp-seat-item ${isHolder ? 'is-holder' : ''}`}>
                              {hasPlayerPage(s.player) ? (
                                <a href={playerHref(s.player)} className="cdp-seat-link">{s.player}</a>
                              ) : (
                                s.player
                              )}{' '}
                              ({Math.round(s.culture)})
                            </span>
                          );
                        })}
                      </div>
                    </td>
                    <td>
                      {g.replay_code ? <CopyCode code={g.replay_code} /> : '—'}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </ScrollTable>
        {data && data.games.pages > 1 && (
          <div className="cdp-pager">
            <span>Page {data.games.page} of {data.games.pages}</span>
            <div className="cdp-pager-actions">
              <button
                type="button"
                className="btn-antique btn-compact"
                disabled={data.games.page <= 1}
                onClick={() => goPage(data.games.page - 1)}
              >
                Previous
              </button>
              <button
                type="button"
                className="btn-antique btn-compact"
                disabled={data.games.page >= data.games.pages}
                onClick={() => goPage(data.games.page + 1)}
              >
                Next
              </button>
            </div>
          </div>
        )}
      </Panel>
    </Panels>
  );
}
