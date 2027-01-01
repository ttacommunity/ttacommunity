/** Two players' challenge results side by side: wins and ties, totals by set, and each challenge's difference. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState, type ReactNode } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { challengePlayer, challengePlayers, RatingsApiError, type ChallengePlayer, type ChallengePlayerSummary } from '@ttac/shared/ratings';
import type { ChallengeTile } from '../lib/challenge-list';
import { challengeSets, compareBests, formatMeasure, measureOf, setLabel, standing, type Measure, type SetId } from '../lib/challenges';
import { ChallengePlayerLink, MeasureSwitch, SetGrid, useChoice, VerifiedSwitch } from './ChallengeParts';
import { useKeptLoad } from './useLoad';
import { useMyPlayer } from './FindMe';
import PlayerSearch, { type OwnName } from './PlayerSearch';
import Waiting from './Waiting';
import Message from './Message';
import { signed } from '@ttac/shared/numbers';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import Panels from './Panels';
import MetricCard, { MetricGrid } from './MetricCard';
import ScrollTable from './ScrollTable';

const SETS: { value: SetId; label: string }[] = [
  { value: 'original', label: tr('Original') },
  { value: 'expansion', label: tr('Expansion') },
  { value: 'mix', label: tr('Random Mix') },
];

/** ChallengeComparePage compares the players the address names (?a= and ?b=), keeping the address in step as they are chosen. */
export default function ChallengeComparePage({ apiUrl, list }: { apiUrl: string; list: ChallengeTile[] }) {
  const [verified, setVerified] = useChoice('verified');
  const [measure, setMeasure] = useChoice('measure');
  const [set, setSet] = useState<SetId>('mix');
  const [a, setA] = useState('');
  const [b, setB] = useState('');
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    setA(params.get('a') ?? '');
    setB(params.get('b') ?? '');
  }, []);
  const v = verified === 'verified';
  const players = useKeptLoad(`players-${verified}`, () => challengePlayers(apiUrl, v));
  const known = players.kind === 'ready' ? players.data.players : [];
  const names = known.map((p) => ({ name: p.player }));
  const find = (name: string) => known.find((p) => p.player.toLowerCase() === name.trim().toLowerCase());
  const pa = find(a);
  const pb = find(b);
  const addMe: OwnName = { player: useMyPlayer(apiUrl), does: 'add', chosen: [pa?.player ?? '', pb?.player ?? ''] };
  const sideA = useKeptLoad(`cmp-${pa?.player}-${verified}`, pa ? () => challengePlayer(apiUrl, pa.player, v).catch(missing) : null);
  const sideB = useKeptLoad(`cmp-${pb?.player}-${verified}`, pb ? () => challengePlayer(apiUrl, pb.player, v).catch(missing) : null);

  const choose = (which: 'a' | 'b', value: string) => {
    (which === 'a' ? setA : setB)(value);
    const url = new URL(window.location.href);
    if (value) url.searchParams.set(which, value);
    else url.searchParams.delete(which);
    history.replaceState(null, '', url);
  };

  return (
    <>
      <PageHeader title={tr('Compare players')}>
        <div className="challenges-pickers">
          <div>
            <label htmlFor="cmp-a">{tr('Player A')}</label>
            <PlayerSearch id="cmp-a" players={names} value={a} onChange={(v) => choose('a', v)} me={pa ? undefined : addMe} />
          </div>
          <span className="muted">{tr('vs')}</span>
          <div>
            <label htmlFor="cmp-b">{tr('Player B')}</label>
            <PlayerSearch id="cmp-b" players={names} value={b} onChange={(v) => choose('b', v)} me={pa && !pb ? addMe : undefined} />
          </div>
        </div>
      </PageHeader>
      <div className="view-bar challenges-bar">
        <div className="challenges-bar-group">
          {pa && pb && <Segmented label={tr('Set')} value={set} onChange={setSet} options={SETS} />}
          {pa && pb && (
            <span className="muted"><Tr text="<1>■</1> ahead · <2>■</2> tied" parts={[(words) => <span className="challenges-ahead">{words}</span>, (words) => <span className="challenges-tied">{words}</span>]} /></span>
          )}
        </div>
        <div className="challenges-bar-group">
          <MeasureSwitch value={measure} onChange={setMeasure} />
          <VerifiedSwitch value={verified} onChange={setVerified} />
        </div>
      </div>
      {players.kind !== 'ready' && <Waiting load={players} what="the players" />}
      {players.kind === 'ready' &&
        [a, b].map(
          (name, i) =>
            name.trim() !== '' &&
            !find(name) && (
              <Message key={i}>
                {v ? tr('No verified entries for “{name}”.', { name }) : tr('No entries for “{name}”.', { name })}
              </Message>
            ),
        )}
      {pa && pb && sideA.kind === 'ready' && sideB.kind === 'ready' && sideA.data && sideB.data && (
        <Comparison a={pa} b={pb} sideA={sideA.data} sideB={sideB.data} list={list} set={set} measure={measure} />
      )}
    </>
  );
}

function missing(e: unknown): null {
  if (e instanceof RatingsApiError && e.status === 404) return null;
  throw e;
}

interface Props {
  a: ChallengePlayerSummary;
  b: ChallengePlayerSummary;
  sideA: ChallengePlayer;
  sideB: ChallengePlayer;
  list: ChallengeTile[];
  set: SetId;
  measure: Measure;
}

function Comparison({ a, b, sideA, sideB, list, set, measure }: Props) {
  const score = compareBests(sideA.bests, sideB.bests);
  const bestA = new Map(sideA.bests.map((x) => [x.challenge, x.domination]));
  const bestB = new Map(sideB.bests.map((x) => [x.challenge, x.domination]));
  const groups = challengeSets(list).find((s) => s.id === set)?.groups ?? [];
  const diff = (x: number, y: number) => (measure === 'rating' ? Math.round((x - y) * 10) / 10 : x - y);
  return (
    <>
      <div className="challenges-stats">
        <MetricGrid>
          <MetricCard label={tr('{player} wins', { player: a.player })} value={score.winsA} tone={STANDING_TONE[standing(score.winsA, score.winsB) ?? 'none']} />
          <MetricCard label={tr('{player} wins', { player: b.player })} value={score.winsB} tone={STANDING_TONE[standing(score.winsB, score.winsA) ?? 'none']} />
          <MetricCard label={tr('Ties')} value={score.ties} tone={score.ties > 0 ? 'draw' : undefined} />
          <MetricCard label={tr('Played by both')} value={score.both} />
        </MetricGrid>
      </div>
      <Panels>
        <Panel label={tr('Totals')}>
          <ScrollTable label={tr('Totals')}>
            <table className="leaderboard-table">
              <caption className="visually-hidden">{tr("The two players' totals, by set and all together")}</caption>
              <thead>
                <tr>
                  <th scope="col">
                    <span className="visually-hidden">{tr('Player')}</span>
                  </th>
                  {SETS.map((s) => (
                    <th key={s.value} scope="col" className="num">
                      {setLabel(s.value)}
                    </th>
                  ))}
                  <th scope="col" className="num">
                    {measure === 'rating' ? tr('Rating') : tr('Total')}
                  </th>
                  <th scope="col" className="num">
                    {tr('Records')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {[
                  [a, b],
                  [b, a],
                ].map(([p, other]) => (
                  <tr key={p.player}>
                    <th scope="row">
                      <ChallengePlayerLink name={p.player} />
                    </th>
                    {SETS.map((s) => (
                      <td key={s.value} className="num">
                        <Lead mine={measureOf(p, measure, s.value)} theirs={measureOf(other, measure, s.value)}>
                          {formatMeasure(measureOf(p, measure, s.value), measure)}
                        </Lead>
                      </td>
                    ))}
                    <td className="num challenges-score">
                      <Lead mine={measureOf(p, measure)} theirs={measureOf(other, measure)}>
                        {formatMeasure(measureOf(p, measure), measure)}
                      </Lead>
                    </td>
                    <td className="num">
                      <Lead mine={p.records} theirs={other.records}>
                        {p.records}
                      </Lead>
                    </td>
                  </tr>
                ))}
                <tr>
                  <th scope="row">{tr('Difference')}</th>
                  {SETS.map((s) => (
                    <td key={s.value} className="num">
                      <Diff value={diff(measureOf(a, measure, s.value), measureOf(b, measure, s.value))} decimals={measure === 'rating' ? 1 : 0} suffix={measure === 'rating' ? '%' : ''} />
                    </td>
                  ))}
                  <td className="num">
                    <Diff value={diff(measureOf(a, measure), measureOf(b, measure))} decimals={measure === 'rating' ? 1 : 0} suffix={measure === 'rating' ? '%' : ''} />
                  </td>
                  <td className="num">
                    <Diff value={a.records - b.records} />
                  </td>
                </tr>
              </tbody>
            </table>
          </ScrollTable>
        </Panel>
        <Panel id="per-challenge" title={tr('Per challenge')}>
          <SetGrid
            groups={groups}
            cell={(c) => {
              const x = bestA.get(c.id);
              const y = bestB.get(c.id);
              if (x === undefined && y === undefined) return <span className="muted">—</span>;
              return (
                <span>
                  <Lead mine={x} theirs={y}>
                    {x ?? '—'}
                  </Lead>
                  <span className="muted"> : </span>
                  <Lead mine={y} theirs={x}>
                    {y ?? '—'}
                  </Lead>
                  {x !== undefined && y !== undefined && (
                    <span>
                      {' '}
                      (<Diff value={x - y} />)
                    </span>
                  )}
                </span>
              );
            }}
          />
        </Panel>
      </Panels>
    </>
  );
}


const STANDING_TONE = { ahead: 'win', tied: 'draw', none: undefined } as const;
const STANDING_CLASS = { ahead: 'challenges-ahead', tied: 'challenges-tied', none: undefined } as const;

/** Lead shows a figure in the win colour when it leads the other player's, the draw colour when they tie, else plain. */
function Lead({ mine, theirs, children }: { mine: number | undefined; theirs: number | undefined; children: ReactNode }) {
  return <span className={STANDING_CLASS[standing(mine, theirs) ?? 'none']}>{children}</span>;
}

/** Diff is a difference to decimals places, A's figure less B's; its sign says who leads, ±0 for none. */
function Diff({ value, decimals = 0, suffix = '' }: { value: number; decimals?: number; suffix?: string }) {
  return (
    <span className="challenges-diff">
      {signed(value, decimals, '±0')}
      {suffix}
    </span>
  );
}
