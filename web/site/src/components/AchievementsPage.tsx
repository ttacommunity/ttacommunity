import { tr } from '@ttac/shared/i18n';
import { currentRun, player as fetchPlayer, playerAchievements, playerResults, type Player, type PlayerResult, type TournamentRecord } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import SortHeader from '@ttac/shared/SortHeader';
import Tr from '@ttac/shared/Tr';
import { useState } from 'react';
import {
  achievementsHref,
  careerCells,
  careerResult,
  cgeTournamentUrl,
  formatTournamentDisplay,
  honorRoll,
  isQnD,
  matchesFilter,
  sortCareer,
  tournamentCategory,
  type Direction,
  type TournamentCategoryFilter,
} from '../lib/achievements';
import { roadHref } from '../lib/player-road';
import { matrixHref, playerHref } from '../lib/player-view';
import { editionName, isPromotion, matchesResult, peak, resultsHref, resultText, resultTotals, tournamentSummaries, victoryRate } from '../lib/results';
import FilterInput from './FilterInput';
import Honours from './Honours';
import MetricCard, { MetricGrid } from './MetricCard';
import Panel from './Panel';
import Panels from './Panels';
import PlayerHeader from './PlayerHeader';
import ResultsSummary from './ResultsSummary';
import ResultsTable from './ResultsTable';
import ScrollTable from './ScrollTable';
import { useLoad } from './useLoad';
import Waiting from './Waiting';
import './PlayerPage.css';
import './AchievementsPage.css';

type Sort = { col: number; dir: Direction } | null;

const CAREER_HEADS = [tr('Tournament'), tr('Career Scope'), tr('Division'), tr('Result')];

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
      hrefs={{ profile: playerHref(player.name), achievements: achievementsHref(player.name), road: roadHref(player.name), years: matrixHref(player.name) }}
    />
  );
}

type Tab = 'tournaments' | 'medals' | 'promotions' | 'totals';

/** Totals lists a player's career totals, as the engine writes them. */
function Totals({ records }: { records: TournamentRecord[] }) {
  const [dirs, setDirs] = useState<Record<number, Direction>>({});
  const [sort, setSort] = useState<Sort>(null);
  const rows = sort === null ? records : sortCareer(records, sort.col, sort.dir);
  const sortBy = (col: number) => {
    const dir = next(dirs, col);
    setDirs({ ...dirs, [col]: dir });
    setSort({ col, dir });
  };
  return (
    <ScrollTable label={tr('Career Totals')}>
      <table className="leaderboard-table records-table">
        <caption className="visually-hidden">{tr("The player's all-time career totals by tournament")}</caption>
        <thead>
          <tr>
            {CAREER_HEADS.map((head, col) => (
              <SortHeader key={head} col={String(col)} sort={shownSort(sort, { col: '0', desc: false })} onSort={(c) => sortBy(Number(c))}>
                {head}
              </SortHeader>
            ))}
            <th>{tr('Career Details')}</th>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 && (
            <tr>
              <td colSpan={5} className="ach-empty">
                {tr('No career totals found for this category or filter.')}
              </td>
            </tr>
          )}
          {rows.map((r, i) => (
            <tr key={i}>
              <td className="ach-career-tournament">
                <TournamentName r={r} />
              </td>
              <td className="ach-career-scope">{r.season}</td>
              <td>{r.division}</td>
              <td className="ach-strong">{careerResult(r)}</td>
              <td className="ach-details">{r.details}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </ScrollTable>
  );
}

/** Records is the player's tournaments, medals, group wins and career totals, narrowed by category and text. */
function Records({ player, results, records }: { player: string; results: PlayerResult[]; records: TournamentRecord[] }) {
  const [tab, setTab] = useState<Tab>('tournaments');
  const [filter, setFilter] = useState('');
  const [category, setCategory] = useState<TournamentCategoryFilter>('all');

  const inCategory = (name: string) => category === 'all' || tournamentCategory(name) === category;
  const shown = results.filter((r) => inCategory(r.tournament) && matchesResult(r, filter));
  const summaries = tournamentSummaries(results.filter((r) => inCategory(r.tournament) && r.tournament.toLowerCase().includes(filter.toLowerCase())));
  const medals = shown.filter((r) => r.medal !== null);
  const promotions = shown.filter(isPromotion);
  const totals = records.filter((r) => r.career && !isQnD(r.tournament) && inCategory(r.tournament) && matchesFilter(careerCells(r), filter));

  return (
    <Panel
      id="ach-records"
      title={tr('Tournament Results')}
      aside={<FilterInput label={tr('Filter tournaments, seasons')} placeholder={tr('Filter tournaments ...')} value={filter} onChange={setFilter} />}
    >
      <Segmented
        label={tr('Records')}
        look="tabs"
        options={[
          { value: 'tournaments', label: `🏆 ${tr('Tournaments ({count})', { count: summaries.length })}` },
          { value: 'medals', label: `🥇 ${tr('Medals ({count})', { count: medals.length })}` },
          { value: 'promotions', label: `🚀 ${tr('Promotions & Group Wins ({count})', { count: promotions.length })}` },
          { value: 'totals', label: `📜 ${tr('All-Time Career Totals ({count})', { count: totals.length })}` },
        ]}
        value={tab}
        onChange={setTab}
      />
      <div className="ach-filters">
        <Segmented
          label={tr('Tournament category')}
          look="filter"
          options={CATEGORY_OPTIONS.map((opt) => ({ value: opt.id, label: opt.label }))}
          value={category}
          onChange={setCategory}
        />
      </div>
      {tab === 'tournaments' && (
        <>
          <p className="ach-intro">
            <Tr text="Choose a tournament to see each time they played in it, or <1>see every result</1>." parts={[(words) => <a href={resultsHref(player)}>{words}</a>]} />
          </p>
          <ResultsSummary player={player} summaries={summaries} />
        </>
      )}
      {tab === 'medals' && <ResultsTable key="medals" player={player} results={medals} caption={tr("The player's medals")} empty={tr('No medals match these filters.')} />}
      {tab === 'promotions' && (
        <ResultsTable key="promotions" player={player} results={promotions} caption={tr("The player's promotions and group wins")} empty={tr('No promotions or group wins match these filters.')} />
      )}
      {tab === 'totals' && <Totals records={totals} />}
    </Panel>
  );
}

/** PeakCard is the best result in one league: the division reached, and the place and season it was. */
function PeakCard({ icon, label, hint, best }: { icon: string; label: string; hint: string; best: PlayerResult | null }) {
  return (
    <MetricCard
      icon={icon}
      label={label}
      value={best?.division || '—'}
      note={best === null ? tr('Not entered yet') : tr('Best: {placement} ({season})', { placement: resultText(best), season: editionName(best) })}
      tone="gold"
      words
      hint={hint}
    />
  );
}

/** AchievementsPage renders the achievements of the player named in the address, from the current run. */
export default function AchievementsPage({ apiUrl }: { apiUrl: string }) {
  const state = useLoad('achievements', async () => {
    const name = new URLSearchParams(window.location.search).get('name') ?? '';
    if (name === '') throw new Error(tr('No player named in the address.'));
    const run = await currentRun(apiUrl);
    const [player, ach, results] = await Promise.all([
      fetchPlayer(apiUrl, run.run_id, name),
      playerAchievements(apiUrl, run.run_id, name),
      playerResults(apiUrl, run.run_id, name),
    ]);
    document.title = tr('{name} - Tournament Achievements & Records | Through the Ages', { name: player.name });
    return { player, ach, results };
  });

  if (state.kind !== 'ready') return <Waiting load={state} what="this player" />;
  const { player, ach, results } = state.data;
  const s = ach.summary;
  const totalMedals = (s?.gold ?? 0) + (s?.silver ?? 0) + (s?.bronze ?? 0);
  const played = resultTotals(results);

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
            <PeakCard icon="🏰" label={tr('Royal League Peak')} hint={tr('Highest division reached in Royal League')} best={peak(results.filter((r) => r.slug === 'royal_league'))} />
            <PeakCard icon="🌍" label={tr('International Peak')} hint={tr('Highest tier reached in International Championship (4P)')} best={peak(results.filter((r) => r.slug === 'international'))} />
            <PeakCard icon="⚔️" label={tr('Intermezzo Peak')} hint={tr('Highest tier reached in Intermezzo (3P)')} best={peak(results.filter((r) => r.slug === 'intermezzo'))} />
            <MetricCard
              icon="📊"
              label={tr('Tournament Record')}
              value={played.games > 0 ? tr('{count} Matches', { count: played.games }) : '—'}
              note={played.games > 0 ? tr('{percent}% Victory Rate', { percent: victoryRate(played) }) : tr('No matches on record')}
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
                : tr('{name} has competed in {seasons} tournament seasons with {matches} competitive matches played ({percent}% win rate).', { name: ach.name, seasons: results.length, matches: played.games, percent: victoryRate(played) })}
            </p>
          </Panel>
        )}
        {s && s.accolades.length > 0 && (
          <Panel id="ach-accolades" title={tr('Featured Career Accolades')} stripe="gold">
            <Honours accolades={s.accolades} />
          </Panel>
        )}
        <Records player={player.name} results={results} records={ach.records} />
      </Panels>
    </div>
  );
}
