/** A player's career years and historical performance page: every reset mode, and the year-by-year career. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, type ReactNode } from 'react';
import { useTip } from '@ttac/shared/Tip';
import {
  currentRun,
  player as fetchPlayer,
  playerCareer,
  type Player,
  type PlayerCareer,
} from '@ttac/shared/ratings';
import * as show from '../lib/leaderboard-display';
import { DEFAULT_VIEW } from '../lib/leaderboard-view';
import { careerPeakYear, scoreYears } from '../lib/career';
import { matrixHref, matrixParams, pageModel, parseMatrixView, profileHref, type MatrixView } from '../lib/player-view';
import { achievementsHref } from '../lib/achievements';
import { roadHref } from '../lib/player-road';
import { recall } from '../lib/remembered';
import { browserStorage } from '@ttac/shared/storage';
import WinLossDraw from './WinLossDraw';
import './PlayerPage.css';
import './MatrixPage.css';
import ScrollTable from './ScrollTable';
import ViewSelectors from './ViewSelectors';
import Waiting from './Waiting';
import { useLoad } from './useLoad';
import Message from './Message';
import PlayerHeader from './PlayerHeader';
import { TitleBadge } from './PlayerMarks';
import { useAddressView, type Address } from './useAddressView';
import Panel from './Panel';
import Panels from './Panels';
import PeakSeason from './PeakSeason';

const ADDRESS: Address<MatrixView> = {
  parse: parseMatrixView,
  params: matrixParams,
  remembers: (v) => ({ ...DEFAULT_VIEW, ...recall(browserStorage()), reset: v.reset, format: v.format }),
};

/** Shows the player's career years and peak season evaluation. */
/** ScoreInfo explains the Score Index column. */
function ScoreInfo() {
  const tip = useTip(
    tr('Composite Performance Index: Evaluates career seasons balancing win rate (wr × 2.0), match volume (wins × 1.5), peak rating bonus, and World Championship title prestige to objectively rank peak performance.'),
  );
  return (
    <span className="score-info" {...tip.props}>
      ℹ️{tip.note}
    </span>
  );
}

export default function MatrixPage({ apiUrl }: { apiUrl: string }) {
  const { view, linkTo } = useAddressView(ADDRESS);
  const run = useLoad('run', () => currentRun(apiUrl).then((r) => r.run_id));


  const runId = run.kind === 'ready' && view.name !== '' ? run.data : null;
  const { name, format } = view;
  const model = pageModel(view.engine, view.reset);
  const profile = useLoad<Player>(`${runId}|${name}`, runId === null ? null : () => fetchPlayer(apiUrl, runId, name));
  const career = useLoad<PlayerCareer>(
    `${runId}|${name}|${format}|${model}`,
    runId === null ? null : () => playerCareer(apiUrl, runId, name, format, model),
  );

  useEffect(() => {
    document.title = tr('{name} - Career Years | Through the Ages', { name: name || tr('Player') });
  }, [name]);

  if (name === '') return <Message>{tr('No player was named. Choose one from the leaderboard.')}</Message>;
  if (run.kind === 'error') return <Waiting load={run} what="the ratings" />;
  if (profile.kind !== 'ready') return <Waiting load={profile} what="this player" />;

  const p = profile.data;
  const years = career.kind === 'ready' ? career.data.years : [];
  const best = careerPeakYear(years, p.peak);
  const formatName = show.formatName(format);

  return (
    <>
      <Header player={p} view={view} />

      <ViewSelectors
        reset={view.reset}
        format={format}
        linkReset={(reset) => linkTo({ ...view, reset })}
        linkFormat={(f) => linkTo({ ...view, format: f })}
      />

      <Panels>
        {best !== null && (
          <PeakSeason season={best} icon="👑" kicker={tr('Career Benchmark Evaluation')}>
            <PeakLine year={best} name={p.name} />
          </PeakSeason>
        )}

        <Panel
          id="matrix-years"
          icon="📅"
          title={tr('Year-by-Year Career Breakdown')}
          subtitle={
            <><Tr text="{count} Seasons Recorded • Format: {format} • Hover on <1>ℹ️ Score Index</1> for composite formula details" parts={[(words) => <strong>{words}</strong>]} values={{ count: years.length, format: formatName }} /></>
          }
        >
          <ScrollTable label={tr('Career by year')}>
            <table className="leaderboard-table career-history-table">
              <caption className="visually-hidden">{tr('Career by year, {format}', { format: formatName })}</caption>
              <thead>
                <tr>
                  <th>{tr('Year')}</th>
                  <th>{tr('Division Tier')}</th>
                  <th>{tr('Season Opps')}</th>
                  <th>{tr('Season W-L-D')}</th>
                  <th>{tr('Season Win %')}</th>
                  <th>{tr('Peak Rating')}</th>
                  <th>{tr('Year-End Rating')}</th>
                  <th>{tr('Career Opps')}</th>
                  <th>{tr('Career Win %')}</th>
                  <th>
                    {tr('Score Index')}
                    <ScoreInfo />
                  </th>
                  <th>{tr('Status')}</th>
                </tr>
              </thead>
              <tbody>
                {scoreYears(years, p.peak).map((y) => {
                  const isBest = best !== null && best.year === y.year;
                  const shown = isBest ? best.title : y.title;
                  return (
                    <tr key={y.year} className={isBest ? 'peak-row' : undefined}>
                      <td>
                        <strong className="career-year">{y.year}</strong>
                        {shown === 'WC' && <TitleBadge title={{ code: 'WC' }} />}
                      </td>
                      <td>{shown !== null ? <TitleBadge title={{ code: shown }} long /> : <span className="career-none">-</span>}</td>
                      <td>{y.opponents}</td>
                      <td>
                        <WinLossDraw wins={y.wins} losses={y.losses} draws={y.draws} />
                      </td>
                      <td>
                        <strong>{y.win_rate.toFixed(1)}%</strong>
                      </td>
                      <td>
                        <strong className="career-peak">{y.peak_rating ? y.peak_rating.toFixed(1) : '-'}</strong>
                      </td>
                      <td>{y.year_end_rating ? y.year_end_rating.toFixed(1) : '-'}</td>
                      <td>{y.career_opponents}</td>
                      <td>{y.career_win_rate.toFixed(1)}%</td>
                      <td className="career-score">{y.score.toFixed(1)}</td>
                      <td>
                        {isBest ? (
                          <span className="status status-gold">👑 {tr('Peak Career Year')}</span>
                        ) : (
                          <span className="career-active">{tr('Active')}</span>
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
    </>
  );
}


function Header({ player, view }: { player: Player; view: MatrixView }) {
  return (
    <PlayerHeader
      player={player}
      back={{ href: profileHref(player.name, view), label: tr('Player Profile') }}
      subtitle={
        <><Tr text="Career Peak Year Evaluation • Format: <1>{format}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ format: show.formatName(view.format) }} /></>
      }
      page="years"
      hrefs={{ profile: profileHref(player.name, view), achievements: achievementsHref(player.name), road: roadHref(player.name), years: matrixHref(player.name, view) }}
    />
  );
}

const strong = (words: ReactNode) => <strong>{words}</strong>;
const figure = (words: ReactNode) => <strong className="peak-year-rating">{words}</strong>;

/** PeakLine says how the player's best year went, with its peak rating and title when they had them. */
function PeakLine({ year, name }: { year: NonNullable<ReturnType<typeof careerPeakYear>>; name: string }) {
  const text = year.peak_rating
    ? year.title !== null
      ? 'In {year}, <1>{name}</1> achieved a dominant <2>{percent}% win rate</2> across <3>{opponents} competitive opponents</3> ({wins} wins, {losses} losses) with a seasonal peak rating of <5>{peak}</5> competing in the <6>{title}</6> division (Composite Performance Index: <4>{score} pts</4>).'
      : 'In {year}, <1>{name}</1> achieved a dominant <2>{percent}% win rate</2> across <3>{opponents} competitive opponents</3> ({wins} wins, {losses} losses) with a seasonal peak rating of <5>{peak}</5> (Composite Performance Index: <4>{score} pts</4>).'
    : year.title !== null
      ? 'In {year}, <1>{name}</1> achieved a dominant <2>{percent}% win rate</2> across <3>{opponents} competitive opponents</3> ({wins} wins, {losses} losses) competing in the <6>{title}</6> division (Composite Performance Index: <4>{score} pts</4>).'
      : 'In {year}, <1>{name}</1> achieved a dominant <2>{percent}% win rate</2> across <3>{opponents} competitive opponents</3> ({wins} wins, {losses} losses) (Composite Performance Index: <4>{score} pts</4>).';
  return (
    <Tr
      text={text}
      parts={[strong, strong, strong, figure, figure, strong]}
      values={{
        year: year.year,
        name,
        percent: year.win_rate.toFixed(1),
        opponents: year.opponents,
        wins: year.wins,
        losses: year.losses,
        score: year.score.toFixed(1),
        peak: year.peak_rating?.toFixed(1),
        title: year.title === null ? '' : show.titleName(year.title),
      }}
    />
  );
}
