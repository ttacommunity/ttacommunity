/** Leaders & Wonders statistics page: appearances, format-adjusted deltas, and Glicko-D expected score deltas. */
import { useEffect, useMemo, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import SortHeader from '@ttac/shared/SortHeader';
import { cardStats, type CardStat, type CardStats } from '@ttac/shared/ratings';
import FeaturePage from './FeaturePage';
import Panel from './Panel';
import Panels from './Panels';
import ScrollTable from './ScrollTable';
import {
  buildCardDetailHref,
  deltaTone,
  eloTone,
  formatCardElo,
  formatCardEloSe,
  formatPctDelta,
  formatScore,
  formatScoreDelta,
  formatWinRate,
  sortCardStats,
  type CardFilterParams,
  type CardSortKey,
} from '../lib/card-stats';
import { AGES, isSkippedCard, statCardById, type CardAge, type CardKind } from '../lib/tta-cards';
import './CardsStatsPage.css';

type FormatFilter = '' | '2p' | '3p' | '4p' | '4p_ffa' | '2v2';
type TimeFilter = 'all' | 'superblitz' | 'rest';
type TierFilter = '' | 'top_15' | 'top_45' | 'top_100' | 'top_250' | 'top_500' | 'top_1000' | 'below_1000';
type MatchupFilter = '' | 'favorite' | 'even' | 'underdog';

const MIN_APPEARANCES = [1, 3, 5, 10, 20];

const WIN_DELTA_NOTE =
  "Format-adjusted Win % delta (prevents Simpson's Paradox): each appearance is compared against the baseline win rate for that exact player count (2P vs 2P, 3P vs 3P, 4P vs 4P), then averaged.";
const SCORE_DELTA_NOTE =
  "Format-adjusted normalized score delta (prevents Simpson's Paradox): each appearance is compared against the baseline normalized score for that exact player count, then averaged.";
const GLICKO_DELTA_NOTE =
  'Objective card strength above opponent rating: average of (actual normalized score − expected score) using continuous Glicko-D ratings from before each game.';
const CARD_ELO_NOTE =
  'Jointly adjusted card strength in Elo points (± standard error) from a Glicko-anchored pairwise logistic model controlling for all other cards held by both players, pre-game ratings, and starting seat. Regularized toward 0 Elo for small samples; hidden for player, seat, or matchup slices.';

function initialParam(name: string): string {
  if (typeof window === 'undefined') return '';
  return new URLSearchParams(window.location.search).get(name)?.trim() ?? '';
}

function initialFormatParam(): FormatFilter {
  const v = initialParam('format');
  if (v === '2p' || v === '3p' || v === '4p' || v === '4p_ffa' || v === '2v2') return v;
  return '';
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

function initialTimeParam(): TimeFilter {
  const v = initialParam('time');
  if (v === 'superblitz' || v === 'rest') return v;
  return 'all';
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

function initialMinAppParam(): number {
  const raw = Number(initialParam('min'));
  return MIN_APPEARANCES.includes(raw) ? raw : 1;
}

function setUrlParam(name: string, value: string) {
  if (typeof window === 'undefined') return;
  const url = new URL(window.location.href);
  if (value) url.searchParams.set(name, value);
  else url.searchParams.delete(name);
  window.history.replaceState(null, '', url.pathname + url.search + url.hash);
}

export default function CardsStatsPage({ apiUrl }: { apiUrl: string }) {
  return <FeaturePage apiUrl={apiUrl} feature="game-cards">{(fetchFn) => <CardsStats apiUrl={apiUrl} fetchFn={fetchFn} />}</FeaturePage>;
}

function CardsStats({ apiUrl, fetchFn }: { apiUrl: string; fetchFn: typeof fetch }) {
  const [playerInput, setPlayerInput] = useState(() => initialParam('player'));
  const [player, setPlayer] = useState(() => initialParam('player'));
  const [format, setFormat] = useState<FormatFilter>(initialFormatParam);
  const [series, setSeries] = useState(() => initialParam('series'));
  const [year, setYear] = useState(() => initialParam('year'));
  const [tier, setTier] = useState<TierFilter>(initialTierParam);
  const [matchup, setMatchup] = useState<MatchupFilter>(initialMatchupParam);
  const [time, setTime] = useState<TimeFilter>(initialTimeParam);
  const [minApp, setMinApp] = useState<number>(initialMinAppParam);
  const [seat, setSeat] = useState<'' | '1' | '2' | '3' | '4'>(initialSeatParam);
  const [rated, setRated] = useState<'all' | 'rated' | 'unrated'>(initialRatedParam);
  const [kind, setKind] = useState<'' | CardKind>('');
  const [age, setAge] = useState<'' | CardAge>('');
  const [sortKey, setSortKey] = useState<CardSortKey>('appearances');
  const [sortDesc, setSortDesc] = useState(true);
  const [data, setData] = useState<CardStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    cardStats(apiUrl, {
      player: player || undefined,
      format: format || undefined,
      series: series || undefined,
      year: year ? Number(year) : undefined,
      tier: tier || undefined,
      matchup: matchup || undefined,
      time,
      seat: seat ? (Number(seat) as 1 | 2 | 3 | 4) : undefined,
      rated,
      kind: kind || undefined,
      age: age || undefined,
    }, fetchFn)
      .then((res) => {
        if (cancelled) return;
        setData(res);
        setLoading(false);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : 'Failed to load card stats');
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, fetchFn, player, format, series, year, tier, matchup, time, seat, rated, kind, age]);

  const sorted = useMemo<CardStat[]>(() => {
    if (!data) return [];
    const filtered = minApp > 1 ? data.cards.filter((c) => c.appearances >= minApp) : data.cards;
    return sortCardStats(filtered, sortKey, sortDesc);
  }, [data, minApp, sortKey, sortDesc]);

  const onSort = (col: string) => {
    const k = col as CardSortKey;
    if (k === sortKey) {
      setSortDesc((d) => !d);
    } else {
      setSortKey(k);
      setSortDesc(k !== 'name' && k !== 'age');
    }
  };

  const applyPlayer = (next: string) => {
    const trimmed = next.trim();
    setPlayerInput(trimmed);
    setPlayer(trimmed);
    setUrlParam('player', trimmed);
  };

  const applyFormat = (next: FormatFilter) => {
    setFormat(next);
    setUrlParam('format', next);
  };

  const applySeries = (next: string) => {
    setSeries(next);
    setUrlParam('series', next);
  };

  const applyYear = (next: string) => {
    setYear(next);
    setUrlParam('year', next);
  };

  const applyTier = (next: TierFilter) => {
    setTier(next);
    setUrlParam('tier', next);
  };

  const applyMatchup = (next: MatchupFilter) => {
    setMatchup(next);
    setUrlParam('matchup', next);
  };

  const applyTime = (next: TimeFilter) => {
    setTime(next);
    setUrlParam('time', next === 'all' ? '' : next);
  };

  const applySeat = (next: '' | '1' | '2' | '3' | '4') => {
    setSeat(next);
    setUrlParam('seat', next);
  };

  const applyRated = (next: 'all' | 'rated' | 'unrated') => {
    setRated(next);
    setUrlParam('rated', next === 'all' ? '' : next);
  };

  const activeFilters: CardFilterParams = { player, format, series, year, tier, matchup, seat, rated, time };

  const applyMinApp = (next: number) => {
    setMinApp(next);
    setUrlParam('min', next > 1 ? String(next) : '');
  };

  const baseline = data?.baseline;

  return (
    <Panels>
      <PageHeader
        title={player ? `Leaders & Wonders — ${player}` : 'Leaders & Wonders'}
        icon="🃏"
        subtitle={
          player
            ? `Personal statistics for ${player} (counting only ${player}'s own seats). Deltas adjust by player count to avoid Simpson's Paradox, and Glicko Δ compares actual results against continuous Glicko-D expectations.`
            : "Appearances, format-adjusted deltas, and continuous Glicko-D expected score deltas across all shared game logs. Score per game is (N − place) / (N − 1), with ties averaged."
        }
      />

      <Panel
        id="cards-filters"
        title="Filters"
        aside={
          data !== null && (
            <span className="tag">
              {data.logged_games} logged {data.logged_games === 1 ? 'game' : 'games'}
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
                placeholder="All logged games"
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
            <span>Time Setting</span>
            <select className="input-antique" value={time} onChange={(e) => applyTime(e.target.value as TimeFilter)}>
              <option value="all">All time settings</option>
              <option value="superblitz">Super Blitz</option>
              <option value="rest">Non-Blitz (Rest)</option>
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

          <label className="csp-field">
            <span>Card Type</span>
            <select className="input-antique" value={kind} onChange={(e) => setKind(e.target.value as typeof kind)}>
              <option value="">Leaders &amp; Wonders</option>
              <option value="leader">Leaders only</option>
              <option value="wonder">Wonders only</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Age</span>
            <select className="input-antique" value={age} onChange={(e) => setAge(e.target.value as typeof age)}>
              <option value="">All ages</option>
              {AGES.map((a) => (
                <option key={a} value={a}>
                  Age {a}
                </option>
              ))}
            </select>
          </label>

          <label className="csp-field">
            <span>Min Appearances</span>
            <select className="input-antique" value={minApp} onChange={(e) => applyMinApp(Number(e.target.value))}>
              {MIN_APPEARANCES.map((n) => (
                <option key={n} value={n}>
                  {n === 1 ? 'All (1+)' : `${n}+ appearances`}
                </option>
              ))}
            </select>
          </label>
        </form>
      </Panel>

      <Panel
        id="cards-table"
        title="Card Statistics"
        aside={
          <a href="/ratings/faq/#leaders-wonders" className="csp-faq-link">
            Methodology &amp; FAQ →
          </a>
        }
      >
        {baseline && baseline.logged_seats > 0 && (
          <div className="csp-baseline">
            <span>
              Baseline ({baseline.logged_seats} {baseline.logged_seats === 1 ? 'seat' : 'seats'}):{' '}
              <strong>{(baseline.win_rate * 100).toFixed(1)}%</strong> Win ·{' '}
              <strong>{baseline.avg_score.toFixed(3)}</strong> Avg Score
            </span>
            {baseline.glicko_seats > 0 && baseline.glicko_delta !== null && baseline.glicko_delta !== undefined && (
              <span>
                Glicko-D Δ:{' '}
                <strong className={`csp-delta ${deltaTone(baseline.glicko_delta)}`}>
                  {formatScoreDelta(baseline.glicko_delta)}
                </strong>{' '}
                ({baseline.glicko_seats} rated)
              </span>
            )}
          </div>
        )}
        {error && <p className="csp-error" role="alert">{error}</p>}
        <ScrollTable label="Leader and wonder statistics">
          <table className="leaderboard-table data-table">
            <thead>
              <tr>
                <SortHeader col="name" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Card
                </SortHeader>
                <th>Type</th>
                <SortHeader col="age" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Age
                </SortHeader>
                <SortHeader col="appearances" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  App.
                </SortHeader>
                <SortHeader col="wins" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Wins
                </SortHeader>
                <SortHeader col="win_rate" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Win %
                </SortHeader>
                <SortHeader col="win_rate_delta" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort} hint={WIN_DELTA_NOTE}>
                  Win % Δ
                </SortHeader>
                <SortHeader col="avg_score" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Avg Score
                </SortHeader>
                <SortHeader col="avg_score_delta" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort} hint={SCORE_DELTA_NOTE}>
                  Score Δ
                </SortHeader>
                <SortHeader col="glicko_delta" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort} hint={GLICKO_DELTA_NOTE}>
                  Glicko Δ
                </SortHeader>
                <SortHeader col="card_elo" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort} hint={CARD_ELO_NOTE}>
                  Card Elo
                </SortHeader>
              </tr>
            </thead>
            <tbody>
              {loading && (
                <tr>
                  <td colSpan={11} className="cell-empty">
                    Loading card statistics…
                  </td>
                </tr>
              )}
              {!loading && sorted.length === 0 && (
                <tr>
                  <td colSpan={11} className="cell-empty">
                    No matching cards.
                  </td>
                </tr>
              )}
              {!loading &&
                sorted.map((c) => {
                  const gApps = c.glicko_appearances ?? 0;
                  const skipped = isSkippedCard(c.id);
                  const img = skipped ? undefined : statCardById(c.id)?.image;
                  return (
                    <tr key={c.id} className={skipped ? 'csp-row-skipped' : undefined}>
                      <td>
                        <a href={buildCardDetailHref(c.id, activeFilters)} className="csp-card-link">
                          {skipped ? (
                            <span className="csp-card-thumb is-skipped" aria-hidden="true">⊘</span>
                          ) : img ? (
                            <img src={img} alt="" className={`csp-card-thumb ${c.kind}`} loading="lazy" />
                          ) : null}
                          <strong>{c.name}</strong>
                        </a>
                      </td>
                      <td>{c.kind === 'leader' ? 'Leader' : 'Wonder'}</td>
                      <td>Age {c.age}</td>
                      <td>{c.appearances}</td>
                      <td>{c.wins}</td>
                      <td>{formatWinRate(c)}</td>
                      <td>
                        <span className={`csp-delta ${deltaTone(c.win_rate_delta)}`}>
                          {formatPctDelta(c.win_rate_delta)}
                        </span>
                      </td>
                      <td>
                        <strong>{formatScore(c)}</strong>
                      </td>
                      <td>
                        <span className={`csp-delta ${deltaTone(c.avg_score_delta)}`}>
                          {formatScoreDelta(c.avg_score_delta)}
                        </span>
                      </td>
                      <td title={gApps > 0 ? `Based on ${gApps} rated ${gApps === 1 ? 'appearance' : 'appearances'}` : 'No prior Glicko-D ratings'}>
                        <strong className={`csp-delta ${deltaTone(c.glicko_delta)}`}>
                          {formatScoreDelta(c.glicko_delta)}
                        </strong>
                      </td>
                      <td
                        title={
                          c.card_elo !== null && c.card_elo !== undefined
                            ? `Joint adjusted card strength: ${formatCardElo(c.card_elo)} Elo${c.card_elo_se !== null && c.card_elo_se !== undefined ? ` (${formatCardEloSe(c.card_elo_se)} SE)` : ''}`
                            : 'Pool-level metric (requires ≥10 rated pairs and no player/seat/matchup filter)'
                        }
                      >
                        <strong className={`csp-delta ${eloTone(c.card_elo, c.card_elo_se)}`}>
                          {formatCardElo(c.card_elo)}
                        </strong>
                        {c.card_elo_se !== null && c.card_elo_se !== undefined && (
                          <span className="csp-elo-se"> {formatCardEloSe(c.card_elo_se)}</span>
                        )}
                      </td>
                    </tr>
                  );
                })}
            </tbody>
          </table>
        </ScrollTable>
      </Panel>
    </Panels>
  );
}
