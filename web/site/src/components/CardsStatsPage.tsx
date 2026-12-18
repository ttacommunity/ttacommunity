/** Leaders & Wonders statistics page: appearances, win rates, and normalized scores across logged games. */
import { useEffect, useMemo, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import SortHeader from '@ttac/shared/SortHeader';
import { cardStats, type CardStat, type CardStats } from '@ttac/shared/ratings';
import { fetchMe } from '../lib/account';
import Panel from './Panel';
import ScrollTable from './ScrollTable';
import { formatScore, formatWinRate, sortCardStats, type CardSortKey } from '../lib/card-stats';
import { AGES, type CardAge, type CardKind } from '../lib/tta-cards';
import './CardsStatsPage.css';

function initialPlayerParam(): string {
  if (typeof window === 'undefined') return '';
  return new URLSearchParams(window.location.search).get('player')?.trim() ?? '';
}

export default function CardsStatsPage({ apiUrl }: { apiUrl: string }) {
  const [playerInput, setPlayerInput] = useState(initialPlayerParam);
  const [player, setPlayer] = useState(initialPlayerParam);
  const [players, setPlayers] = useState<'' | '2' | '3' | '4'>('');
  const [seat, setSeat] = useState<'' | '1' | '2' | '3' | '4'>('');
  const [rated, setRated] = useState<'all' | 'rated' | 'unrated'>('all');
  const [kind, setKind] = useState<'' | CardKind>('');
  const [age, setAge] = useState<'' | CardAge>('');
  const [sortKey, setSortKey] = useState<CardSortKey>('appearances');
  const [sortDesc, setSortDesc] = useState(true);
  const [data, setData] = useState<CardStats | null>(null);
  const [isAdmin, setIsAdmin] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchMe(apiUrl)
      .then((me) => {
        if (!cancelled) setIsAdmin(me?.admin_role === 'admin');
      })
      .catch(() => {
        if (!cancelled) setIsAdmin(false);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    cardStats(apiUrl, {
      player: player || undefined,
      players: players ? (Number(players) as 2 | 3 | 4) : undefined,
      seat: seat ? (Number(seat) as 1 | 2 | 3 | 4) : undefined,
      rated,
      kind: kind || undefined,
      age: age || undefined,
    })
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
  }, [apiUrl, player, players, seat, rated, kind, age]);

  const sorted = useMemo<CardStat[]>(() => {
    if (!data) return [];
    return sortCardStats(data.cards, sortKey, sortDesc);
  }, [data, sortKey, sortDesc]);

  const onSort = (col: string) => {
    const k = col as CardSortKey;
    if (k === sortKey) {
      setSortDesc((d) => !d);
    } else {
      setSortKey(k);
      setSortDesc(k === 'appearances' || k === 'wins' || k === 'avg_score');
    }
  };

  const applyPlayer = (next: string) => {
    const trimmed = next.trim();
    setPlayerInput(trimmed);
    setPlayer(trimmed);
    if (typeof window !== 'undefined') {
      const url = new URL(window.location.href);
      if (trimmed) url.searchParams.set('player', trimmed);
      else url.searchParams.delete('player');
      window.history.replaceState(null, '', url.pathname + url.search + url.hash);
    }
  };

  return (
    <div className="csp-wrap">
      <PageHeader
        title={player ? `Leaders & Wonders — ${player}` : 'Leaders & Wonders'}
        icon="🃏"
        subtitle={
          player
            ? `Personal statistics for ${player} (counting only ${player}'s own seats). Score per game is (N − place) / (N − 1), with ties averaged.`
            : 'Appearances and normalized finishing scores across all shared game logs. Score per game is (N − place) / (N − 1), with ties averaged (2P: 1 / 0; 3P: 1 / 0.5 / 0; 4P: 1 / 0.667 / 0.333 / 0).'
        }
      />

      <Panel
        id="cards-filters"
        title="Filters"
        aside={
          <>
            {data !== null && (
              <span className="tag">
                {data.logged_games} logged {data.logged_games === 1 ? 'game' : 'games'}
              </span>
            )}
            {isAdmin && (
              <a href="/ratings/cards/sprites/" className="btn-antique btn-compact">
                🖼️ Manage Sprites
              </a>
            )}
          </>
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
              <button type="submit" className="btn-antique btn-compact">
                Apply
              </button>
              {player && (
                <button
                  type="button"
                  className="btn-antique btn-compact"
                  onClick={() => applyPlayer('')}
                >
                  Clear
                </button>
              )}
            </div>
          </label>

          <label className="csp-field">
            <span>Player Count</span>
            <select className="input-antique" value={players} onChange={(e) => setPlayers(e.target.value as typeof players)}>
              <option value="">All formats</option>
              <option value="2">2-Player</option>
              <option value="3">3-Player</option>
              <option value="4">4-Player</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Starting Seat</span>
            <select className="input-antique" value={seat} onChange={(e) => setSeat(e.target.value as typeof seat)}>
              <option value="">All seats</option>
              <option value="1">Seat 1</option>
              <option value="2">Seat 2</option>
              <option value="3">Seat 3</option>
              <option value="4">Seat 4</option>
            </select>
          </label>

          <label className="csp-field">
            <span>Game Type</span>
            <select className="input-antique" value={rated} onChange={(e) => setRated(e.target.value as typeof rated)}>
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
        </form>
      </Panel>

      <Panel id="cards-table" title="Card Statistics">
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
                  Appearances
                </SortHeader>
                <SortHeader col="wins" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Wins
                </SortHeader>
                <th>Win %</th>
                <SortHeader col="avg_score" sort={{ col: sortKey, desc: sortDesc }} onSort={onSort}>
                  Avg Score
                </SortHeader>
              </tr>
            </thead>
            <tbody>
              {loading && (
                <tr>
                  <td colSpan={7} className="cell-empty">
                    Loading card statistics…
                  </td>
                </tr>
              )}
              {!loading && sorted.length === 0 && (
                <tr>
                  <td colSpan={7} className="cell-empty">
                    No matching cards.
                  </td>
                </tr>
              )}
              {!loading &&
                sorted.map((c) => (
                  <tr key={c.id}>
                    <td>
                      <strong>{c.name}</strong>
                    </td>
                    <td>{c.kind === 'leader' ? 'Leader' : 'Wonder'}</td>
                    <td>Age {c.age}</td>
                    <td>{c.appearances}</td>
                    <td>{c.wins}</td>
                    <td>{formatWinRate(c)}</td>
                    <td>
                      <strong>{formatScore(c)}</strong>
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </ScrollTable>
      </Panel>
    </div>
  );
}
