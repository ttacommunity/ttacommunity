import { tr } from '@ttac/shared/i18n';
import { useEffect, useMemo, useState } from 'react';
import SortHeader from '@ttac/shared/SortHeader';
import Segmented from '@ttac/shared/Segmented';
import { currentRun, player as fetchPlayer, playerAchievements, type Player, type TournamentRecord } from '@ttac/shared/ratings';
import {
  bestResultsPerTournament,
  canonicalTournamentName,
  careerCells,
  careerResult,
  cgeTournamentUrl,
  formatTournamentDisplay,
  honorRoll,
  isMedal,
  isPromotion,
  isQnD,
  majorBestResults,
  matchesFilter,
  matchesTournamentFilter,
  recordCategory,
  seasonCells,
  seasonDisplay,
  sortCareer,
  sortSeasons,
  sortTournaments,
  tournamentCategory,
  tournamentOverviews,
  CATEGORY_ICON,
  achievementsHref,
  type Direction,
  type TournamentCategoryFilter,
} from '../lib/achievements';
import './PlayerPage.css';
import './AchievementsPage.css';
import { matrixHref, playerHref } from '../lib/player-view';
import FilterInput from './FilterInput';
import MedalResult from './MedalResult';
import ScrollTable from './ScrollTable';
import Waiting from './Waiting';
import { counted } from '@ttac/shared/numbers';
import { useLoad } from './useLoad';
import PlayerHeader from './PlayerHeader';
import Panel from './Panel';
import Panels from './Panels';
import MetricCard, { MetricGrid } from './MetricCard';
import Honours from './Honours';

type Sort = { col: number; dir: Direction } | null;

const SEASON_HEADS = [tr('Date of Finish'), tr('Tournament'), tr('Season'), tr('Division / Tier'), tr('Result')];
const TOURNAMENT_HEADS = [tr('Tournament'), tr('Seasons Played'), tr('Highest Division Result'), tr('Career Record (W - L - D)')];
const DRILLDOWN_HEADS = [tr('Date of Finish'), tr('Season'), tr('Division / Tier'), tr('Result')];
const CAREER_HEADS = [tr('Tournament'), tr('Career Scope'), tr('Division'), tr('Result')];
const BEST_HEADS = [tr('Tournament'), tr('Best Season'), tr('Division / Tier'), tr('Best Result'), tr('Career Details')];

const CATEGORY_OPTIONS: { id: TournamentCategoryFilter; label: string }[] = [
  { id: 'all', label: tr('All Tournaments') },
  { id: 'major', label: tr('Major Circuits') },
  { id: 'slam', label: tr('Grand Slams & Cups') },
  { id: 'ladder', label: tr('Ladders & Leagues') },
  { id: 'community', label: tr('Community Events') },
];

/** shownSort is a table's sort as its headers show it: the one chosen, else the order the table starts in (fallback). */
function shownSort(sort: Sort, fallback: { col: string; desc: boolean } | null): { col: string; desc: boolean } | null {
  return sort === null ? fallback : { col: String(sort.col), desc: sort.dir === 'desc' };
}

function next(dirs: Record<number, Direction>, col: number): Direction {
  return (dirs[col] ?? 'asc') === 'asc' ? 'desc' : 'asc';
}

function TournamentName({ r }: { r: TournamentRecord }) {
  const displayName = formatTournamentDisplay(r.tournament);
  const url = cgeTournamentUrl(r.tournament, r.season);
  if (url === null) return <>{displayName}</>;
  return (
    <a href={url} target="_blank" rel="noopener noreferrer" className="tournament-cge-link" title={tr('Open official CGE Tournament page')}>
      {displayName} <span className="external-link-icon">↗</span>
    </a>
  );
}

function Header({ player }: { player: Player }) {
  return (
    <PlayerHeader
      player={player}
      back={{ href: playerHref(player.name), label: tr('Player Profile') }}
      page="achievements"
      hrefs={{ profile: playerHref(player.name), achievements: achievementsHref(player.name), years: matrixHref(player.name) }}
    />
  );
}

type HighlightMode = 'medals' | 'promotions' | 'best' | 'hof';

function Records({ records }: { records: TournamentRecord[] }) {
  const [tab, setTab] = useState<'seasons' | 'highlights'>('seasons');
  const [filter, setFilter] = useState('');
  const [category, setCategory] = useState<TournamentCategoryFilter>('all');
  const [selectedTournament, setSelectedTournament] = useState<string | null>(null);

  const allTournaments = useMemo(() => tournamentOverviews(records), [records]);
  const seasonRecords = useMemo(() => records.filter((r) => !r.career), [records]);
  const medalRecords = useMemo(() => seasonRecords.filter(isMedal), [seasonRecords]);
  const promotionRecords = useMemo(() => seasonRecords.filter(isPromotion), [seasonRecords]);
  const bestRecords = useMemo(() => bestResultsPerTournament(seasonRecords), [seasonRecords]);
  const hofRecords = useMemo(() => records.filter((r) => r.career && !isQnD(r.tournament)), [records]);

  // Smart default highlight mode based on player's achievements
  const initialHighlight: HighlightMode =
    medalRecords.length > 0 ? 'medals' : promotionRecords.length > 0 ? 'promotions' : 'best';
  const [highlightMode, setHighlightMode] = useState<HighlightMode>(initialHighlight);

  const [tournamentSort, setTournamentSort] = useState<Sort>(null);
  const [tournamentDirs, setTournamentDirs] = useState<Record<number, Direction>>({});
  const [shownTournaments, setShownTournaments] = useState(() => allTournaments);

  const [drilldownSort, setDrilldownSort] = useState<Sort>(null);
  const [drilldownDirs, setDrilldownDirs] = useState<Record<number, Direction>>({ 0: 'desc' });

  const [careerSort, setCareerSort] = useState<Sort>(null);
  const [careerDirs, setCareerDirs] = useState<Record<number, Direction>>({});
  const [shownHof, setShownHof] = useState(() => hofRecords);

  useEffect(() => {
    setShownTournaments(allTournaments);
    setShownHof(hofRecords);
  }, [allTournaments, hofRecords]);

  const selectedOverview = allTournaments.find((t) => t.tournament === selectedTournament) ?? null;
  const selectedTournamentSeasons = useMemo(() => {
    if (!selectedTournament) return [];
    return records.filter((r) => !r.career && canonicalTournamentName(r.tournament) === selectedTournament);
  }, [records, selectedTournament]);

  const [shownDrilldownSeasons, setShownDrilldownSeasons] = useState<TournamentRecord[]>([]);

  useEffect(() => {
    setShownDrilldownSeasons(selectedTournamentSeasons);
    setDrilldownSort(null);
    setDrilldownDirs({ 0: 'desc' });
  }, [selectedTournament, selectedTournamentSeasons]);

  const sortTournamentsBy = (col: number) => {
    const dir = next(tournamentDirs, col);
    setTournamentDirs({ ...tournamentDirs, [col]: dir });
    setTournamentSort({ col, dir });
    setShownTournaments(sortTournaments(shownTournaments, col, dir));
  };

  const sortDrilldownBy = (col: number) => {
    const dir = next(drilldownDirs, col);
    setDrilldownDirs({ ...drilldownDirs, [col]: dir });
    setDrilldownSort({ col, dir });
    const seasonColMap: Record<number, number> = { 0: 0, 1: 2, 2: 3, 3: 4 };
    const targetCol = seasonColMap[col] ?? 0;
    setShownDrilldownSeasons(sortSeasons(shownDrilldownSeasons, targetCol, dir));
  };

  const sortCareerBy = (col: number) => {
    const dir = next(careerDirs, col);
    setCareerDirs({ ...careerDirs, [col]: dir });
    setCareerSort({ col, dir });
    setShownHof(sortCareer(shownHof, col, dir));
  };


  // Filter records by category
  const activeTournaments =
    category === 'all'
      ? shownTournaments
      : shownTournaments.filter((t) => t.category === category);
  const activeMedals =
    category === 'all' ? medalRecords : medalRecords.filter((r) => tournamentCategory(r.tournament) === category);
  const activePromotions =
    category === 'all'
      ? promotionRecords
      : promotionRecords.filter((r) => tournamentCategory(r.tournament) === category);
  const activeBest =
    category === 'all' ? bestRecords : bestRecords.filter((r) => tournamentCategory(r.tournament) === category);
  const activeHof =
    category === 'all' ? shownHof : shownHof.filter((r) => tournamentCategory(r.tournament) === category);

  const activeHighlights =
    highlightMode === 'medals'
      ? activeMedals
      : highlightMode === 'promotions'
        ? activePromotions
        : highlightMode === 'best'
          ? activeBest
          : activeHof;

  const handleCategoryChange = (cat: TournamentCategoryFilter) => {
    setCategory(cat);
    setSelectedTournament(null);
  };

  const handleTabChange = (newTab: 'seasons' | 'highlights') => {
    setTab(newTab);
    setSelectedTournament(null);
  };

  const selectedCgeUrl = selectedOverview
    ? cgeTournamentUrl(selectedOverview.tournament, selectedOverview.bestRecord.season)
    : null;

  return (
    <Panel
      id="ach-records"
      title={tr('Historical Tournament Records')}
      aside={
        <FilterInput
          label={tr('Filter tournaments, seasons')}
          placeholder={tr('Filter tournaments ...')}
          value={filter}
          onChange={setFilter}
        />
      }
    >
      <Segmented
        label={tr('Records')}
        look="tabs"
        options={[
          { value: 'seasons', label: `🏆 ${tr('Tournaments ({count})', { count: activeTournaments.length })}` },
          { value: 'highlights', label: `🎖️ ${tr('Career Highlights ({count})', { count: activeHighlights.length })}` },
        ]}
        value={tab}
        onChange={handleTabChange}
      />

      <div className="ach-category-filters">
        <Segmented
          label={tr('Tournament category')}
          look="filter"
          options={CATEGORY_OPTIONS.map((opt) => ({ value: opt.id, label: opt.label }))}
          value={category}
          onChange={handleCategoryChange}
        />
      </div>

      {tab === 'seasons' ? (
        selectedTournament === null ? (
          <div>
            <ScrollTable label={tr('Tournaments')}>
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr('Tournaments the player has played, with their results')}</caption>
                <thead>
                  <tr>
                    {TOURNAMENT_HEADS.map((head, col) => (
                      <SortHeader key={head} col={String(col)} sort={shownSort(tournamentSort, null)} onSort={(c) => sortTournamentsBy(Number(c))}>
                        {head}
                      </SortHeader>
                    ))}
                    <th className="ach-action-head">{tr('Action')}</th>
                  </tr>
                </thead>
                <tbody>
                  {activeTournaments.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="ach-empty">
                        {tr('No tournaments found for this category.')}
                      </td>
                    </tr>
                  ) : (
                    activeTournaments.map((t) => {
                      const cgeUrl = cgeTournamentUrl(t.tournament, t.bestRecord.season);
                      return (
                        <tr
                          key={t.tournament}
                          className="ach-row-clickable"
                          onClick={() => setSelectedTournament(t.tournament)}
                          hidden={!matchesTournamentFilter(t, filter)}
                        >
                          <td className="ach-tournament">
                            <div className="ach-tournament-name-wrap">
                              <span className="ach-category-icon" title={t.category}>
                                {CATEGORY_ICON[recordCategory(t.tournament)]}
                              </span>
                              <span className="ach-tournament-title">
                                {formatTournamentDisplay(t.tournament)}
                              </span>
                              {cgeUrl && (
                                <a
                                  href={cgeUrl}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  className="tournament-cge-link"
                                  title={tr('Open official CGE Tournament page')}
                                  onClick={(e) => e.stopPropagation()}
                                >
                                  <span className="external-link-icon">↗</span>
                                </a>
                              )}
                            </div>
                          </td>
                          <td className="ach-seasons-cell">
                            <span className="pill">
                              {counted(t.seasonsCount, 'season')}
                            </span>
                          </td>
                          <td>
                            <div className="ach-best-tier">
                              <span className="ach-division-label">{t.bestRecord.division}</span>
                              <MedalResult r={t.bestRecord} />
                            </div>
                          </td>
                          <td>
                            <div className="ach-record-summary">
                              <span className="record-stat">
                                {t.wins}W - {t.losses}L{t.draws > 0 ? ` - ${t.draws}D` : ''}
                              </span>
                              {t.totalMatches > 0 && (
                                <span className="pill pill-win">{t.winRate.toFixed(1)}%</span>
                              )}
                            </div>
                          </td>
                          <td className="ach-action-cell">
                            <button
                              type="button"
                              className="btn-antique btn-compact"
                              title={tr('View all seasons of this tournament')}
                              onClick={(e) => {
                                e.stopPropagation();
                                setSelectedTournament(t.tournament);
                              }}
                            >
                              {tr('Explore')} ➔
                            </button>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </ScrollTable>
          </div>
        ) : (
          <div className="ach-drilldown-view">
            <div className="view-bar ach-drilldown-header">
              <button
                type="button"
                className="btn-antique"
                onClick={() => setSelectedTournament(null)}
              >
                « {tr('Back to all tournaments')}
              </button>
              {selectedOverview && (
                <div className="ach-drilldown-info">
                  <div className="ach-drilldown-title">
                    <span className="ach-category-icon" title={selectedOverview.category}>
                      {CATEGORY_ICON[recordCategory(selectedOverview.tournament)]}
                    </span>
                    <h3 className="ach-drilldown-name">
                      {formatTournamentDisplay(selectedOverview.tournament)}
                    </h3>
                    {selectedCgeUrl && (
                      <a
                        href={selectedCgeUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="tournament-cge-link"
                        title={tr('Open official CGE Tournament page')}
                      >
                        <span className="external-link-icon">↗</span>
                      </a>
                    )}
                  </div>
                  <div className="ach-drilldown-summary">
                    <span className="pill">
                      {counted(selectedOverview.seasonsCount, 'edition')}
                    </span>
                    <span className="record-stat">
                      {tr(selectedOverview.draws > 0 ? '{total}: {wins}W - {losses}L - {draws}D ({percent}% win rate)' : '{total}: {wins}W - {losses}L ({percent}% win rate)', {
                        total: counted(selectedOverview.totalMatches, 'match', 'matches'),
                        wins: selectedOverview.wins,
                        losses: selectedOverview.losses,
                        draws: selectedOverview.draws,
                        percent: selectedOverview.winRate.toFixed(1),
                      })}
                    </span>
                  </div>
                </div>
              )}
            </div>

            <ScrollTable label={tr('Seasons')}>
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr("The player's editions of the chosen tournament")}</caption>
                <thead>
                  <tr>
                    {DRILLDOWN_HEADS.map((head, col) => (
                      <SortHeader key={head} col={String(col)} sort={shownSort(drilldownSort, { col: '0', desc: true })} onSort={(c) => sortDrilldownBy(Number(c))}>
                        {head}
                      </SortHeader>
                    ))}
                    <th>{tr('Details')}</th>
                  </tr>
                </thead>
                <tbody>
                  {shownDrilldownSeasons.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="ach-empty">
                        {tr('No seasons found.')}
                      </td>
                    </tr>
                  ) : (
                    shownDrilldownSeasons.map((r, i) => {
                      const cells = seasonCells(r);
                      return (
                        <tr key={i} hidden={!matchesFilter(cells, filter)}>
                          <td className="ach-date">{cells[0]}</td>
                          <td className="ach-strong">{seasonDisplay(r)}</td>
                          <td>{r.division}</td>
                          <td>
                            <MedalResult r={r} />
                          </td>
                          <td className="ach-details">{r.details}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </ScrollTable>
          </div>
        )
      ) : (
        <div>
          <div className="ach-sub-tabs">
            <Segmented
              label={tr('Career highlights view')}
              look="tabs"
              options={[
                { value: 'medals', label: `🥇 ${tr('Major Medals ({count})', { count: activeMedals.length })}` },
                { value: 'promotions', label: `🚀 ${tr('Promotions & Group Wins ({count})', { count: activePromotions.length })}` },
                { value: 'best', label: `⭐ ${tr('Best per Tournament ({count})', { count: activeBest.length })}` },
                { value: 'hof', label: `📜 ${tr('All-Time Career Totals ({count})', { count: activeHof.length })}` },
              ]}
              value={highlightMode}
              onChange={setHighlightMode}
            />
          </div>

          <ScrollTable label={tr('Highlights')}>
            {highlightMode === 'hof' ? (
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr("The player's all-time career totals by tournament")}</caption>
                <thead>
                  <tr>
                    {CAREER_HEADS.map((head, col) => (
                      <SortHeader key={head} col={String(col)} sort={shownSort(careerSort, { col: '0', desc: false })} onSort={(c) => sortCareerBy(Number(c))}>
                        {head}
                      </SortHeader>
                    ))}
                    <th>{tr('Career Details')}</th>
                  </tr>
                </thead>
                <tbody>
                  {activeHof.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="ach-empty">
                        {tr('No career totals found for this category or filter.')}
                      </td>
                    </tr>
                  ) : (
                    activeHof.map((r, i) => (
                      <tr key={i} hidden={!matchesFilter(careerCells(r), filter)}>
                        <td className="ach-career-tournament">
                          <TournamentName r={r} />
                        </td>
                        <td className="ach-career-scope">{r.season}</td>
                        <td>{r.division}</td>
                        <td className="ach-strong">{careerResult(r)}</td>
                        <td className="ach-details">{r.details}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            ) : highlightMode === 'promotions' ? (
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr("The player's promotions and group wins")}</caption>
                <thead>
                  <tr>
                    <th>{tr('Date of Finish')}</th>
                    <th>{tr('Tournament')}</th>
                    <th>{tr('Season')}</th>
                    <th>{tr('Division / Tier')}</th>
                    <th>{tr('Status')}</th>
                    <th>{tr('Details')}</th>
                  </tr>
                </thead>
                <tbody>
                  {activePromotions.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="ach-empty">
                        {tr('No division promotions or lower-tier group wins registered for this category.')}
                      </td>
                    </tr>
                  ) : (
                    activePromotions.map((r, i) => {
                      const cells = seasonCells(r);
                      return (
                        <tr key={i} hidden={!matchesFilter(cells, filter)}>
                          <td className="ach-date">{cells[0]}</td>
                          <td className="ach-tournament">
                            <TournamentName r={r} />
                          </td>
                          <td className="ach-strong">{r.season}</td>
                          <td>{r.division}</td>
                          <td>
                            <span className="status status-good">🚀 {tr('Promoted ({placement})', { placement: r.placement })}</span>
                          </td>
                          <td className="ach-details">{r.details}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            ) : highlightMode === 'best' ? (
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr("The player's best result in each tournament")}</caption>
                <thead>
                  <tr>
                    {BEST_HEADS.map((head) => (
                      <th key={head}>{head}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {activeBest.length === 0 ? (
                    <tr>
                      <td colSpan={5} className="ach-empty">
                        {tr('No tournament records found for this category.')}
                      </td>
                    </tr>
                  ) : (
                    activeBest.map((r, i) => {
                      const cells = seasonCells(r);
                      return (
                        <tr key={i} hidden={!matchesFilter(cells, filter)}>
                          <td className="ach-tournament">
                            <TournamentName r={r} />
                          </td>
                          <td className="ach-strong">{r.season}</td>
                          <td>{r.division}</td>
                          <td>
                            <MedalResult r={r} />
                          </td>
                          <td className="ach-details">{r.details}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            ) : (
              <table className="leaderboard-table records-table">
                <caption className="visually-hidden">{tr("The player's major medals")}</caption>
                <thead>
                  <tr>
                    {SEASON_HEADS.map((head) => (
                      <th key={head} scope="col">
                        {head}
                      </th>
                    ))}
                    <th>{tr('Details')}</th>
                  </tr>
                </thead>
                <tbody>
                  {activeMedals.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="ach-empty">
                        {tr('No major medal finishes recorded for this category. Check out Promotions & Group Wins or Best per Tournament!')}
                      </td>
                    </tr>
                  ) : (
                    activeMedals.map((r, i) => {
                      const cells = seasonCells(r);
                      return (
                        <tr key={i} hidden={!matchesFilter(cells, filter)}>
                          <td className="ach-date">{cells[0]}</td>
                          <td className="ach-tournament">
                            <TournamentName r={r} />
                          </td>
                          <td className="ach-strong">{r.season}</td>
                          <td>{r.division}</td>
                          <td>
                            <MedalResult r={r} />
                          </td>
                          <td className="ach-details">{r.details}</td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            )}
          </ScrollTable>
        </div>
      )}
    </Panel>
  );
}

/** AchievementsPage renders the achievements of the player named in the address, from the current run. */
export default function AchievementsPage({ apiUrl }: { apiUrl: string }) {
  const state = useLoad('achievements', async () => {
    const name = new URLSearchParams(window.location.search).get('name') ?? '';
    if (name === '') throw new Error(tr('No player named in the address.'));
    const run = await currentRun(apiUrl);
    const [player, ach] = await Promise.all([fetchPlayer(apiUrl, run.run_id, name), playerAchievements(apiUrl, run.run_id, name)]);
    document.title = tr('{name} - Tournament Achievements & Records | Through the Ages', { name: player.name });
    return { player, ach };
  });

  if (state.kind !== 'ready') return <Waiting load={state} what="this player" />;
  const { player, ach } = state.data;
  const s = ach.summary;
  const totalMedals = (s?.gold ?? 0) + (s?.silver ?? 0) + (s?.bronze ?? 0);
  const best = majorBestResults(ach.records);

  return (
    <div className="achievements-page">
      <Header player={player} />
      <Panels>
        {totalMedals > 0 ? (
          <MetricGrid>
            {s?.world_titles && s.world_titles > 0 ? (
              <MetricCard icon="👑" label="World Championships" value={s.world_titles} tone="gold" hint={tr('World Championship titles in Through the Ages')} />
            ) : null}
            <MetricCard icon="🥇" label={tr('Major Gold Medals')} value={s?.gold ?? 0} tone="gold" hint={tr('1st place gold medals in major circuits (World Championship, International Championship, Intermezzo, Royal League Emperor)')} />
            <MetricCard icon="🥈" label={tr('Major Silver Medals')} value={s?.silver ?? 0} tone="silver" hint={tr('2nd place silver medals in major circuits (World Championship, International Championship, Intermezzo, Royal League Emperor)')} />
            <MetricCard icon="🥉" label={tr('Major Bronze Medals')} value={s?.bronze ?? 0} tone="bronze" hint={tr('3rd place bronze medals in major circuits (World Championship, International Championship, Intermezzo, Royal League Emperor)')} />
          </MetricGrid>
        ) : (
          <MetricGrid>
            <MetricCard
              icon="🏰"
              label={tr('Royal League Peak')}
              value={best.rl ? best.rl.division : '—'}
              note={best.rl ? tr('Best: {placement} ({season})', { placement: best.rl.placement, season: best.rl.season }) : tr('Not entered yet')}
              tone="gold"
              words
              hint={tr('Highest division reached in Royal League')}
            />
            <MetricCard
              icon="🌍"
              label={tr('International Peak')}
              value={best.ic ? best.ic.division : '—'}
              note={best.ic ? tr('Best: {placement} ({season})', { placement: best.ic.placement, season: best.ic.season }) : tr('Not entered yet')}
              tone="gold"
              words
              hint={tr('Highest tier reached in International Championship (4P)')}
            />
            <MetricCard
              icon="⚔️"
              label={tr('Intermezzo Peak')}
              value={best.im ? best.im.division : '—'}
              note={best.im ? tr('Best: {placement} ({season})', { placement: best.im.placement, season: best.im.season }) : tr('Not entered yet')}
              tone="gold"
              words
              hint={tr('Highest tier reached in Intermezzo (3P)')}
            />
            <MetricCard
              icon="📊"
              label={tr('Tournament Record')}
              value={best.totalMatches > 0 ? tr('{count} Matches', { count: best.totalMatches }) : '—'}
              note={best.totalMatches > 0 ? tr('{percent}% Victory Rate', { percent: best.winRate.toFixed(1) }) : tr('No matches on record')}
              tone="gold"
              words
              hint={tr('Career competitive tournament matches and victory rate')}
            />
          </MetricGrid>
        )}

        {s && (
          <Panel id="ach-honor-roll" icon="🏅" title={tr('Career Tournament Honor Roll')} stripe="gold">
            <p className="ach-honor-roll">
              {totalMedals > 0
                ? honorRoll(ach.name, s)
                : tr('{name} has competed in {seasons} tournament seasons with {matches} competitive matches played ({percent}% win rate).', { name: ach.name, seasons: ach.records.filter((r) => !r.career).length, matches: best.totalMatches, percent: best.winRate.toFixed(1) })}
            </p>
          </Panel>
        )}
        {s && s.accolades.length > 0 && (
          <Panel id="ach-accolades" title={tr('Featured Career Accolades')} stripe="gold">
            <Honours accolades={s.accolades} />
          </Panel>
        )}
        <Records records={ach.records} />
      </Panels>
    </div>
  );
}
