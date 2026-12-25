/** The weekly challenge's winners: a finished event, its champions and each week's winner and runner-up. */
import { tr } from '@ttac/shared/i18n';
import { formatDay } from '@ttac/shared/time';
import { challengeWeeks, type ChallengePlacing } from '@ttac/shared/ratings';
import type { ChallengeTile } from '../lib/challenge-list';
import { challengeHref, challengePicture, champions, placingSeparators } from '../lib/challenges';
import { ChallengePlayerLink } from './ChallengeParts';
import { useLoad } from './useLoad';
import Waiting from './Waiting';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import ScrollTable from './ScrollTable';

/** ChallengeWeeklyPage loads the weeks and lists them. */
export default function ChallengeWeeklyPage({ apiUrl, list }: { apiUrl: string; list: ChallengeTile[] }) {
  const load = useLoad('weeks', () => challengeWeeks(apiUrl));
  return (
    <>
      <PageHeader
        title={tr('Weekly Challenge winners')}
        subtitle={
          <>
            {tr("From September 2024 to July 2025, a Random Mix challenge was featured every week, and the best verified domination by Sunday 15:00 (European time) won. The event has ended; here are its champions, for old times' sake.")}
          </>
        }
      />
      {load.kind !== 'ready' ? (
        <Waiting load={load} what="the weekly winners" />
      ) : (
        <>
          <p className="challenges-champions">
            {champions(load.data.weeks).map(([name, wins]) => (
              <span key={name} className="pill">
                <ChallengePlayerLink name={name} /> × {wins}
              </span>
            ))}
          </p>
          <Panel label={tr('Weeks')}>
            <ScrollTable label={tr('Weekly challenges')}>
              <table className="leaderboard-table">
                <caption className="visually-hidden">{tr('Each week of the weekly challenge, its challenge and who won')}</caption>
                <thead>
                  <tr>
                    <th scope="col" className="num">
                      #
                    </th>
                    <th scope="col">{tr('Week of')}</th>
                    <th scope="col">{tr('Challenge')}</th>
                    <th scope="col">{tr('Winner')}</th>
                    <th scope="col">{tr('Runner-up')}</th>
                  </tr>
                </thead>
                <tbody>
                  {load.data.weeks.map((w) => (
                    <tr key={w.week}>
                      <td className="num">{w.week}</td>
                      <td className="muted">{formatDay(w.week_of)}</td>
                      <td>
                        <a className="challenges-inline" href={challengeHref(w.challenge)}>
                          <img src={challengePicture(w.challenge)} alt="" width={34} height={28} loading="lazy" />
                          {list.find((c) => c.id === w.challenge)?.name ?? w.challenge}
                        </a>
                      </td>
                      <td>
                        <Placings list={w.winners} />
                      </td>
                      <td>
                        <Placings list={w.runners_up} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </ScrollTable>
          </Panel>
        </>
      )}
    </>
  );
}

/** Placings lists names with their dominations, "&" joining a tie. */
function Placings({ list }: { list: ChallengePlacing[] }) {
  if (list.length === 0) return <span className="muted">—</span>;
  const before = placingSeparators(list);
  return (
    <>
      {list.map((p, i) => (
        <span key={p.player}>
          {before[i]}
          <ChallengePlayerLink name={p.player} /> <span className="muted">{p.domination}</span>
        </span>
      ))}
    </>
  );
}
