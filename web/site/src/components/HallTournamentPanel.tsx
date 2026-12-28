/** One tournament's panel on the Hall of Fame: its latest podiums and who has most, or its season champions, with what it is about and the way to its page. */
import Markdown from '@ttac/shared/Markdown';
import { tr } from '@ttac/shared/i18n';
import { formatDay } from '@ttac/shared/time';
import type { HallPodium, HallTournament } from '@ttac/shared/ratings';
import Inset from '@ttac/shared/Inset';
import { catalogueHref } from '../lib/catalogue-view';
import { latestPodiums, panelFigures, placeHolders, podiumTitle, teamTitle, winsText } from '../lib/hall-of-fame';
import type { Place } from '../lib/player-link';
import { hasTables, tablesHref } from '../lib/season-tables';
import { ContentsLink, hallAnchor } from './PageContents';
import Highlight from './Highlight';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import './HallTournamentPanel.css';

const MEDALS = ['🥇', '🥈', '🥉'];
const PLACES: (1 | 2 | 3)[] = [1, 2, 3];

/** Holder names who holds a place or a title: a player, or a team by its name, any earlier names, and its two players. */
function Holder({ players, team = '', earlier, place }: { players: string[]; team?: string; earlier?: string[]; place?: Place }) {
  if (players.length === 1) return <PlayerLink name={players[0] ?? ''} place={place} />;
  return (
    <span className="hof-team">
      <span className="hof-team-name">{teamTitle(team, earlier)}</span>
      {players.map((name) => (
        <PlayerLink key={name} name={name} place={place} />
      ))}
    </span>
  );
}

/** Holders lists everyone holding one place of a podium, those sharing it side by side. */
function Holders({ podium, place }: { podium: HallPodium; place: 1 | 2 | 3 }) {
  return (
    <span className="hof-holders">
      {placeHolders(podium, place).map((x) => (
        <Holder key={x.players.join(' ')} players={x.players} team={x.team} place={place} />
      ))}
    </span>
  );
}

/** HallTournamentPanel shows tournament t as the Hall of Fame does. */
export default function HallTournamentPanel({ t }: { t: HallTournament }) {
  const latest = latestPodiums(t.podiums);
  const champion = t.champions[t.champions.length - 1];
  const empty = t.podiums.length === 0 && champion === undefined;
  return (
    <Panel
      id={hallAnchor(t.slug)}
      icon={t.card.icon || '📜'}
      title={t.name}
      subtitle={
        <span className="hof-figures">
          {panelFigures(t).map((figure) => (
            <span key={figure} className="pill">
              {figure}
            </span>
          ))}
        </span>
      }
      aside={
        <>
          {t.card.tagline !== '' && <span className="tag">{t.card.tagline}</span>}
          {!t.rated && <span className="tag">{tr('Unrated')}</span>}
          <ContentsLink of="hall-of-fame" />
        </>
      }
    >
      <div className="hof-split">
        <div>
          {latest.length > 0 && (
            <>
              <h3 className="hof-sub">{tr('Latest podiums')}</h3>
              <div className="champions-highlight-grid">
                {latest.map((p) => (
                  <Highlight key={p.season}>
                    <div className="wcs-podium-card">
                      <div className="champ-highlight-avatar">🏆</div>
                      <div className="champ-highlight-info">
                        <div className="wcs-edition-title">{hasTables(t.slug) ? <a href={tablesHref(t.slug, { season: p.season })}>{podiumTitle(t, p)}</a> : podiumTitle(t, p)}</div>
                        <div className="champ-highlight-desc">{tr('Finished {date}', { date: formatDay(p.finished) })}</div>
                        <div className="wcs-podium-places">
                          {PLACES.filter((place) => placeHolders(p, place).length > 0).map((place) => (
                            <div key={place} className="wcs-place-row">
                              <span aria-hidden="true">{MEDALS[place - 1]}</span>
                              <Holders podium={p} place={place} />
                            </div>
                          ))}
                        </div>
                      </div>
                    </div>
                  </Highlight>
                ))}
              </div>
              {t.most_podiums.length > 0 && (
                <>
                  <h3 className="hof-sub">{tr('Most podiums')}</h3>
                  <ScrollTable label={tr('Most podiums in {name}', { name: t.name })}>
                    <table className="leaderboard-table wcs-table">
                      <caption className="visually-hidden">{tr('Most podiums in {name}', { name: t.name })}</caption>
                      <thead>
                        <tr>
                          <th scope="col" className="col-rank-narrow">
                            {tr('Rank')}
                          </th>
                          <th scope="col">{t.teams ? tr('Team') : tr('Player')}</th>
                          <th scope="col" className="col-center">
                            🥇
                          </th>
                          <th scope="col" className="col-center">
                            🥈
                          </th>
                          <th scope="col" className="col-center">
                            🥉
                          </th>
                          <th scope="col" className="col-right">
                            {tr('Total')}
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {t.most_podiums.map((m, i) => (
                          <tr key={m.players.join(' ')}>
                            <td className="cell-rank">#{i + 1}</td>
                            <td>
                              <Holder players={m.players} team={m.team} earlier={m.earlier_teams} />
                            </td>
                            <td className="col-center">{m.gold}</td>
                            <td className="col-center">{m.silver}</td>
                            <td className="col-center">{m.bronze}</td>
                            <td className="col-right">{m.gold + m.silver + m.bronze}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </ScrollTable>
                </>
              )}
            </>
          )}
          {champion !== undefined && (
            <>
              <h3 className="hof-sub">{tr('Latest champion')}</h3>
              <div className="champions-highlight-grid">
                <Highlight>
                  <div className="wcs-podium-card">
                    <div className="champ-highlight-avatar">🏆</div>
                    <div className="champ-highlight-info">
                      <div className="wcs-edition-title">{podiumTitle(t, champion)}</div>
                      <div className="champ-highlight-desc">{tr('Decided {date}', { date: formatDay(champion.decided) })}</div>
                      <div className="wcs-podium-places">
                        <div className="wcs-place-row">
                          <span aria-hidden="true">🥇</span>
                          <span className="hof-holders">
                            {champion.players.map((name) => (
                              <PlayerLink key={name} name={name} place={1} />
                            ))}
                          </span>
                        </div>
                      </div>
                    </div>
                  </div>
                </Highlight>
              </div>
              <h3 className="hof-sub">{tr('Most wins')}</h3>
              <ScrollTable label={tr('Most wins in {name}', { name: t.name })}>
                <table className="leaderboard-table wcs-table">
                  <caption className="visually-hidden">{tr('Most {seasons} won in {name}', { seasons: tr(`${t.season_name}s`).toLowerCase(), name: t.name })}</caption>
                  <thead>
                    <tr>
                      <th scope="col" className="col-rank-narrow">
                        {tr('Rank')}
                      </th>
                      <th scope="col">{tr('Player')}</th>
                      <th scope="col" className="col-right">
                        {tr('Wins')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {t.most_wins.map((w, i) => (
                      <tr key={w.name}>
                        <td className="cell-rank">#{i + 1}</td>
                        <td>
                          <PlayerLink name={w.name} />
                        </td>
                        <td className="col-right">{winsText(w.wins)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </ScrollTable>
            </>
          )}
          {empty && (
            <>
              <h3 className="hof-sub">{tr('Latest podiums')}</h3>
              <p className="podium-intro">{tr('No podiums recorded.')}</p>
            </>
          )}
        </div>
        <div className="hof-about">
          <h3 className="hof-sub">{tr('About')}</h3>
          <Inset>
            <div className="hof-about-body">
              {t.card.summary !== '' ? <div className="hof-about-text"><Markdown text={t.card.summary} /></div> : <p className="podium-intro">{tr('No description yet.')}</p>}
              <a className="btn-antique" href={catalogueHref(t.slug)}>
                {tr('Rules, seasons & games')} →
              </a>
            </div>
          </Inset>
        </div>
      </div>
      {t.podiums.length > latest.length && (
        <details className="hof-fold">
          <summary>{tr('All {count} podiums', { count: t.podiums.length })}</summary>
          <ScrollTable label={tr('Every podium of {name}', { name: t.name })}>
            <table className="leaderboard-table wcs-table">
              <caption className="visually-hidden">{tr('Every podium of {name}, latest first', { name: t.name })}</caption>
              <thead>
                <tr>
                  <th scope="col">{tr(t.season_name)}</th>
                  <th scope="col">{tr('🥇 Gold')}</th>
                  <th scope="col">{tr('🥈 Silver')}</th>
                  <th scope="col">{tr('🥉 Bronze')}</th>
                </tr>
              </thead>
              <tbody>
                {t.podiums
                  .slice()
                  .reverse()
                  .map((p) => (
                    <tr key={p.season}>
                      <td className="cell-rank">{hasTables(t.slug) ? <a href={tablesHref(t.slug, { season: p.season })}>{p.season}</a> : p.season}</td>
                      {PLACES.map((place) => (
                        <td key={place}>
                          <Holders podium={p} place={place} />
                        </td>
                      ))}
                    </tr>
                  ))}
              </tbody>
            </table>
          </ScrollTable>
        </details>
      )}
      {t.champions.length > 1 && (
        <details className="hof-fold">
          <summary>{tr('All {count} champions', { count: t.champions.length })}</summary>
          <ScrollTable label={tr('Every champion of {name}', { name: t.name })}>
            <table className="leaderboard-table wcs-table">
              <caption className="visually-hidden">{tr('Every champion of {name}, latest first', { name: t.name })}</caption>
              <thead>
                <tr>
                  <th scope="col">{tr(t.season_name)}</th>
                  <th scope="col">{tr('Champion')}</th>
                  <th scope="col" className="col-right">
                    {tr('Decided')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {t.champions
                  .slice()
                  .reverse()
                  .map((c) => (
                    <tr key={c.season}>
                      <td className="cell-rank">{c.season}</td>
                      <td>
                        <span className="hof-holders">
                          {c.players.map((name) => (
                            <PlayerLink key={name} name={name} />
                          ))}
                        </span>
                      </td>
                      <td className="col-right">{formatDay(c.decided)}</td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </ScrollTable>
        </details>
      )}
    </Panel>
  );
}
