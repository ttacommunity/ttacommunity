/** Upstream's Hall of Fame series page: the series' text, figures, trophyboard, and best seasons and games. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, type ReactNode } from 'react';
import { CircuitRulesPanel } from './RegulationsPanel';
import TrophyboardPanel from './TrophyboardPanel';
import GameRecordsPanel from './GameRecordsPanel';
import StoriesPanel, { type StoryView } from './StoriesPanel';
import { currentRun, tournamentSeries, type TournamentSeries, type TrophyRow } from '@ttac/shared/ratings';
import { catalogueHref } from '../lib/catalogue-view';
import { cardView } from '../lib/tournament-card';
import TournamentHero from './TournamentHero';
import { TitleBadge } from './PlayerMarks';
import PlayerLink from './PlayerLink';
import { waitingText } from '../lib/waiting';
import { circuitEra, circuitRules, circuitTitle, leaguePoints, seriesRecord, showsWorldChampion, type Circuit, type Major } from '../lib/tournament-series';
import { count } from '@ttac/shared/numbers';
import Message from './Message';
import { useLoad } from './useLoad';
import Panel from './Panel';
import Panels from './Panels';
import ScrollTable from './ScrollTable';


function WorldChampion() {
  return <TitleBadge title={{ code: 'WC' }} />;
}

/** TitleMark shows the board's title in the site's title badges; WC only on the World Championship's board. */
function TitleMark({ row, series }: { row: TrophyRow; series: string }) {
  if (series === 'worlds' && (row.title === 'WC' || row.world_champion)) return <WorldChampion />;
  if (row.title === 'WC') return null;
  return row.title ? <TitleBadge title={{ code: row.title }} /> : null;
}

/** TournamentSeriesPage loads the current run's results for a circuit, with its card, rules and stories as admin writes them. */
export default function TournamentSeriesPage({ apiUrl, slug }: { apiUrl: string; slug: Circuit }) {
  const load = useLoad(slug, () => currentRun(apiUrl).then((r) => tournamentSeries(apiUrl, r.run_id, slug)));

  const data = load.kind === 'ready' ? load.data : null;
  const waiting = waitingText(load, 'the records') ?? '';
  const card = cardView(data?.card);
  const name = data?.name ?? '';
  useEffect(() => {
    if (data !== null) document.title = circuitTitle(data.name);
  }, [data]);
  const rules = data === null ? null : circuitRules(data.members);

  return (
    <>
      <TournamentHero
        card={card}
        title={name}
        subtitle={card.subtitle}
        facts={[
          { label: tr('Recorded Matches'), value: data ? count(data.games) : '…' },
          { label: tr('Seasons / Editions'), value: data ? tr('{count} Editions', { count: data.seasons }) : '…' },
          { label: tr('Cadence & Schedule'), value: data ? (card.cadence ?? '') : '…', words: true },
          { label: tr('Historical Era'), value: data ? circuitEra(data.first_game) : '…', words: true },
        ]}
      />

      <Panels>
        {data !== null && data.members.length > 0 && (
          <Panel id="series-members" icon={card.icon} title={tr('Tournaments in the {name}', { name })}>
            <div className="series-members-list">
              {data.members.map((m) => (
                <a key={m.slug} href={catalogueHref(m.slug)} className="btn-antique">
                  {m.name} &rarr;
                </a>
              ))}
            </div>
          </Panel>
        )}
        <SeriesSections
          content={{ slug, name }}
          data={data}
          waiting={waiting}
          regulations={rules === null ? null : <CircuitRulesPanel tournaments={rules} />}
          stories={data?.stories ?? []}
        />
      </Panels>
    </>
  );
}

/** SeriesSections shows a series' rules, trophyboard, stories and best seasons and games, as upstream's series page does; data null is loading, with waiting shown. */
export function SeriesSections({
  content,
  data,
  waiting,
  regulations,
  stories,
}: {
  content: Major;
  data: TournamentSeries | null;
  waiting: string;
  /** The rules beside the trophyboard; left out where the page shows them elsewhere. */
  regulations?: ReactNode;
  stories: readonly StoryView[];
}) {
  const honours = content.slug === 'grand_slams';
  const board = (
    <TrophyboardPanel rows={data?.board ?? null} waiting={waiting} mark={(b) => <TitleMark row={b} series={content.slug} />} honours={honours} />
  );
  return (
    <>
      {regulations === undefined ? (
        board
      ) : (
        <div className="content-two-col">
          {regulations}
          {board}
        </div>
      )}

      <StoriesPanel stories={stories} />

      {(data === null || data.season_records.length > 0) && (
        <Panel
          id="season-records"
          icon="🏆"
          title={tr('Premier Division All-Time Seasonal Records ({name})', { name: content.name })}
          aside={<span className="tag">{tr('Highest Seasonal League Points')}</span>}
        >
          <p className="records-intro">
            {tr('All-time highest cumulative league points achieved in a single premier division season (4P: 6/3/1/0 pts; 3P: 5/2/0 pts; 2P: 2/1/0 pts; ties split points equally). 9 Seasons have been played prior to the CGE official tournament page tracking, so to find the corresponding season there you need to subtract 9.')}
          </p>
          <ScrollTable label={tr('Season records')}>
            <table className="leaderboard-table trophy-table">
              <caption className="visually-hidden">{tr('The ten highest-scoring top-division seasons')}</caption>
              <thead>
                <tr>
                  <th scope="col" className="col-rank">
                    {tr('Rank')}
                  </th>
                  <th scope="col">{tr('Competitor')}</th>
                  <th scope="col" className="col-right">
                    {tr('League Points')}
                  </th>
                  <th scope="col" className="col-center">
                    {tr('Record')}
                  </th>
                  <th scope="col">{tr('Season & Division')}</th>
                  <th scope="col" className="col-right">
                    {tr('Season Date')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {data === null ? (
                  <Message form="row" colSpan={6}>
                    {waiting}
                  </Message>
                ) : (
                  data.season_records.map((s, i) => (
                    <tr key={`${s.season} ${s.name}`}>
                      <td className="cell-rank">#{i + 1}</td>
                      <td>
                        <PlayerLink name={s.name} /> {showsWorldChampion(content.slug, s.world_champion) && <WorldChampion />}
                      </td>
                      <td className="cell-points">{leaguePoints(s.points)}</td>
                      <td className="cell-record">
                        <span className="cell-record-value">{seriesRecord(content.slug, s.placings)}</span>
                      </td>
                      <td className="cell-muted">{tr('Season {season} ({division})', { season: s.season, division: s.division })}</td>
                      <td className="cell-date">{s.last_played}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </ScrollTable>
        </Panel>
      )}

      <GameRecordsPanel
        records={data?.game_records ?? null}
        waiting={waiting}
        title={tr('Premier Division Highest Single-Match Scores ({name})', { name: content.name })}
        intro={tr('Historic single-match cultural scoring peaks achieved in premier division competition (e.g. Master 1, Emperor, Championship Playoff Brackets) from official tournament match logs with full opponent matchups.')}
        slug={content.slug}
      />
    </>
  );
}
