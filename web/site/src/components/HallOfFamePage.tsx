/** The Hall of Fame: the World Champions, every rated tournament's podiums or season champions, the all-time tables, and the community's unrated tournaments apart. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { count } from '@ttac/shared/numbers';
import { currentRun, hallOfFame } from '@ttac/shared/ratings';
import { catalogueHref } from '../lib/catalogue-view';
import { hallFigures } from '../lib/hall-of-fame';
import PlayerLink from './PlayerLink';
import { TitleBadge } from './PlayerMarks';
import { legendMark, majorMedals, majorTitles, seriesHref, titleCell } from '../lib/tournament-series';
import PageContents, { ContentsLink, hallAnchor } from './PageContents';
import HallTournamentPanel from './HallTournamentPanel';
import { tablesHref } from '../lib/season-tables';
import ScrollTable from './ScrollTable';
import { waitingText } from '../lib/waiting';
import Message from './Message';
import { useLoad } from './useLoad';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import Panels from './Panels';
import Highlight from './Highlight';

const WORLD_BADGES = ['WC', 'WCS', 'WCB'] as const;

/** HallOfFamePage loads the current run's Hall of Fame, in one request, and shows it. */
export default function HallOfFamePage({ apiUrl }: { apiUrl: string }) {
  const load = useLoad('hall', () => currentRun(apiUrl).then((r) => hallOfFame(apiUrl, r.run_id)));

  const data = load.kind === 'ready' ? load.data : null;
  const waiting = waitingText(load, 'the Hall of Fame') ?? '';
  const tournaments = data?.tournaments ?? [];
  const worlds = tournaments.find((t) => t.slug === 'worlds');
  const rated = tournaments.filter((t) => t.rated && t.slug !== 'worlds');
  const community = tournaments.filter((t) => !t.rated);
  const figures = data === null ? null : hallFigures(tournaments);

  return (
    <>
      <PageHeader
        icon="🏛️"
        title={tr('Official Through the Ages Hall of Fame')}
        subtitle={tr('The definitive historical registry of competitive Through the Ages achievements. Explore verified trophyboards, matchdata-derived season champions, World Championship playoff bracket analytics, and career milestones of Master+ competitors.')}
      >
        <div className="tournaments-stats-bar">
          <div className="pill">
            <Tr text="Rated tournaments: <1>{count}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ count: figures?.rated ?? '…' }} />
          </div>
          <div className="pill">
            <Tr text="Podiums: <1>{count}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ count: figures?.podiums ?? '…' }} />
          </div>
          <div className="pill">
            <Tr text="Season champions: <1>{count}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ count: figures?.champions ?? '…' }} />
          </div>
          <div className="pill">
            <Tr text="Games: <1>{count}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ count: figures ? count(figures.games) : '…' }} />
          </div>
          <div className="pill">
            <Tr text="Since: <1>{year}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ year: figures?.since ?? '…' }} />
          </div>
          <a className="btn-antique" href={catalogueHref()}>
            {tr('Every Tournament')} →
          </a>
          {community.length > 0 && (
            <a className="btn-quiet" href="#hof-community">
              {tr('Community tournaments')} ↓
            </a>
          )}
        </div>
      </PageHeader>

      <Panels>
        <Panel label={tr('Contents')}>
          <PageContents
            of="hall-of-fame"
            groups={[
              { title: 'World Championship', links: [{ id: 'hof-world-championship', name: tr('World Champions & annual podiums') }] },
              { title: tr('Rated tournaments'), links: rated.map((t) => ({ id: hallAnchor(t.slug), name: t.name })) },
              {
                title: tr('All-time tables'),
                links: [
                  { id: 'hof-majors', name: tr('Major circuits') },
                  { id: 'hof-cups', name: tr('Grand Slams & cups') },
                  { id: 'hof-ladders', name: tr('Ladders') },
                ],
              },
              { title: tr('Community tournaments'), links: community.map((t) => ({ id: hallAnchor(t.slug), name: t.name })) },
            ]}
          />
        </Panel>

        <Panel id="hof-world-championship" icon="👑" title={tr('World Championship Hall of Fame & Annual Podiums')} aside={<ContentsLink of="hall-of-fame" />}>
          <p className="podium-intro">
            {tr('The official annual World Championship crowns the definitive global Through the Ages champion. Below are the verified podiums (Gold 🥇, Silver 🥈, Bronze 🥉) across each contested edition.')}
          </p>
          <div className="champions-highlight-grid">
            {(worlds?.podiums ?? [])
              .filter((p) => p.in_champions)
              .slice()
              .reverse()
              .map((p) => (
                <Highlight key={p.season}>
                  <div className="wcs-podium-card">
                    <div className="champ-highlight-avatar">🏆</div>
                    <div className="champ-highlight-info">
                      <div className="wcs-edition-title">{p.tables !== null ? <a href={tablesHref(p.tables.tournament, p.tables)}>World Championship {p.season}</a> : `World Championship ${p.season}`}</div>
                      <div className="wcs-podium-places">
                        {p.places
                          .filter((x) => x.place >= 1 && x.place <= 3)
                          .map((x) => (
                            <div key={`${x.place} ${x.players.join(' ')}`} className="wcs-place-row">
                              <TitleBadge title={{ code: WORLD_BADGES[x.place - 1] ?? 'WCB' }} />
                              <PlayerLink name={x.players[0] ?? ''} />
                            </div>
                          ))}
                      </div>
                    </div>
                  </div>
                </Highlight>
              ))}
          </div>
          <a className="btn-antique" href={catalogueHref('worlds')}>
            {tr('Rules, seasons & games')} →
          </a>
        </Panel>

        {rated.map((t) => (
          <HallTournamentPanel key={t.slug} t={t} />
        ))}

        <Panel
          id="hof-majors"
          icon="👑"
          title={tr('All-Time Major Circuits Hall of Fame')}
          subtitle={tr('Verified Premier Division titles and podium medals won strictly in the 4 official major circuits: World Championship, International Championship (3/4P), Intermezzo Championship (3P), and Royal League (2P).')}
          aside={
            <>
              <span className="tag">{tr('Major League Titles Only')}</span>
              <ContentsLink of="hall-of-fame" />
            </>
          }
        >
          <ScrollTable label={tr('Titles and medals')}>
            <table className="leaderboard-table wcs-table">
              <caption className="visually-hidden">{tr('Titles and podium medals across the four major circuits')}</caption>
              <thead>
                <tr>
                  <th scope="col" className="col-rank-wide">
                    {tr('Rank')}
                  </th>
                  <th scope="col">{tr('Competitor')}</th>
                  <th scope="col" className="col-center">
                    {tr('Major Titles')} 🏆
                  </th>
                  <th scope="col" className="col-center">
                    World (WCS) 👑
                  </th>
                  <th scope="col" className="col-center">
                    International (4P) 🌐
                  </th>
                  <th scope="col" className="col-center">
                    Intermezzo (3P) ⚔️
                  </th>
                  <th scope="col" className="col-center">
                    Royal League (2P) 👑
                  </th>
                  <th scope="col" className="col-right">
                    {tr('Major Medals (🥇 / 🥈 / 🥉)')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {data === null ? (
                  <Message form="row" colSpan={8}>
                    {waiting}
                  </Message>
                ) : (
                  data.legends.map((l, i) => {
                    const mark = legendMark(l);
                    return (
                      <tr key={l.name}>
                        <td className="cell-rank">#{i + 1}</td>
                        <td>
                          <PlayerLink name={l.name} />{' '}
                          {mark === 'WC' && <TitleBadge title={{ code: 'WC' }} />}
                          {mark === 'GM' && <TitleBadge title={{ code: 'GM' }} />}
                        </td>
                        <td className="cell-titles">{majorTitles(l)}</td>
                        <td className="cell-world">{titleCell(l.world_titles, true)}</td>
                        <td className="cell-international">{titleCell(l.international_titles)}</td>
                        <td className="cell-intermezzo">{titleCell(l.intermezzo_titles)}</td>
                        <td className="cell-royal">{titleCell(l.royal_league_titles)}</td>
                        <td className="cell-medals">{majorMedals(l)}</td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </ScrollTable>
        </Panel>

        <div className="hof-two-col">
          <Panel
            id="hof-cups"
            icon="🎾"
            title={tr('All-Time Grand Slams & Cups Hall of Fame')}
            subtitle={tr('Survivors Cup, Wimbledon TTA, Eiffel Tower, Slow Burn & Major Opens')}
            aside={
              <>
                <a className="btn-quiet btn-compact" href={seriesHref('grand_slams')}>
                  {tr('Full trophyboard')} →
                </a>
                <ContentsLink of="hall-of-fame" />
              </>
            }
          >
            <ScrollTable label={tr('Cup medallists')}>
              <table className="leaderboard-table wcs-table">
                <caption className="visually-hidden">{tr("The cups' leading medallists")}</caption>
                <thead>
                  <tr>
                    <th scope="col" className="col-rank-narrow">
                      {tr('Rank')}
                    </th>
                    <th scope="col">{tr('Competitor')}</th>
                    <th scope="col" className="col-center">
                      {tr('🥇 Gold')}
                    </th>
                    <th scope="col" className="col-center">
                      {tr('🥈 Silver')}
                    </th>
                    <th scope="col">{tr('Notable Cup Titles')}</th>
                  </tr>
                </thead>
                <tbody>
                  {data === null ? (
                    <Message form="row" colSpan={5}>
                      {waiting}
                    </Message>
                  ) : (
                    data.grand_slams.map((g, i) => (
                      <tr key={g.name}>
                        <td className="cell-rank">#{i + 1}</td>
                        <td>
                          <PlayerLink name={g.name} />
                        </td>
                        <td className="cell-gold">{g.gold}</td>
                        <td className="cell-silver">{g.silver}</td>
                        <td className="cell-cups">{g.details}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </ScrollTable>
          </Panel>

          <Panel
            id="hof-ladders"
            icon="🪜"
            title={tr('All-Time Competitive Ladders Hall of Fame')}
            subtitle={tr('Top competitors on the Mercurial, Sodium, and Transcontinental (TCL) challenge ladders')}
            aside={
              <>
                <a className="btn-quiet btn-compact" href={seriesHref('ladders')}>
                  {tr('Full trophyboard')} →
                </a>
                <ContentsLink of="hall-of-fame" />
              </>
            }
          >
            <ScrollTable label={tr('Ladder winners')}>
              <table className="leaderboard-table wcs-table">
                <caption className="visually-hidden">{tr("The ladders' most winning players")}</caption>
                <thead>
                  <tr>
                    <th scope="col" className="col-rank-narrow">
                      {tr('Rank')}
                    </th>
                    <th scope="col">{tr('Competitor')}</th>
                    <th scope="col" className="col-right">
                      {tr('Ladder Wins')}
                    </th>
                    <th scope="col" className="col-right">
                      {tr('Matches')}
                    </th>
                    <th scope="col" className="col-center">
                      {tr('Win Rate')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {data === null ? (
                    <Message form="row" colSpan={5}>
                      {waiting}
                    </Message>
                  ) : (
                    data.ladders.map((l, i) => (
                      <tr key={l.name}>
                        <td className="cell-rank">#{i + 1}</td>
                        <td>
                          <PlayerLink name={l.name} />
                        </td>
                        <td className="cell-wins">{l.wins} W</td>
                        <td className="cell-games">{l.games}</td>
                        <td className="cell-rate">{l.win_rate?.toFixed(1)}%</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </ScrollTable>
          </Panel>
        </div>

        {community.length > 0 && (
          <>
            <Panel
              id="hof-community"
              icon="🤝"
              title={tr('Community tournaments')}
              subtitle={tr('Long-running tournaments the site shows but does not rate. Their results count for no rating or title.')}
              aside={
                <>
                  <span className="tag">{tr('Unrated')}</span>
                  <ContentsLink of="hall-of-fame" />
                </>
              }
            />
            {community.map((t) => (
              <HallTournamentPanel key={t.slug} t={t} />
            ))}
          </>
        )}
      </Panels>
    </>
  );
}
