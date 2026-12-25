/** A player's challenge page: their figures, their best on each challenge, what to play next, and their latest entries. */
import Tr from '@ttac/shared/Tr';
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { formatDate, viewerZone } from '@ttac/shared/time';
import { challengePlayer, RatingsApiError, type ChallengePlayer, type ChallengePlayerBest, type ChallengePlayerSummary } from '@ttac/shared/ratings';
import type { ChallengeTile } from '../lib/challenge-list';
import { challengeHref, challengeSets, compareHref, formatMeasure, measureOf, nameParam, playedInSet, playNext, setLabel, type Measure, type SetId } from '../lib/challenges';
import { BugTag, MeasureSwitch, ProofLink, ProofMark, SetGrid, useChoice } from './ChallengeParts';
import { useKeptLoad } from './useLoad';
import Waiting from './Waiting';
import Message from './Message';
import { counted } from '@ttac/shared/numbers';
import Note from '@ttac/shared/Note';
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

type Counting = 'verified' | 'as-if' | 'all';

/** ChallengePlayerPage loads the player the address names and shows their results. */
export default function ChallengePlayerPage({ apiUrl, list }: { apiUrl: string; list: ChallengeTile[] }) {
  const [name, setName] = useState<string | null>(null);
  const [verified, setVerified] = useChoice('verified');
  const [asIf, setAsIf] = useState(false);
  const [measure, setMeasure] = useChoice('measure');
  const [set, setSet] = useState<SetId>('mix');
  useEffect(() => setName(nameParam(window.location.search)), []);
  const counting: Counting = verified === 'all' ? 'all' : asIf ? 'as-if' : 'verified';
  const load = useKeptLoad(
    `player-${name}-${counting}`,
    name === null || name === ''
      ? null
      : () =>
          challengePlayer(apiUrl, name, verified === 'verified', counting === 'as-if').catch((e: unknown) => {
            if (e instanceof RatingsApiError && e.status === 404) return null;
            throw e;
          }),
  );
  const choose = (c: Counting) => {
    setVerified(c === 'all' ? 'all' : 'verified');
    setAsIf(c === 'as-if');
  };

  if (name === '') return <Message>{tr('Choose a player from the players list.')}</Message>;
  if (load.kind !== 'ready') return <Waiting load={load} what="this player" />;
  if (load.data === null) {
    return (
      <PageHeader title={name} subtitle={tr('No entries for this player.')} />
    );
  }
  const p = load.data;
  return (
    <>
      <PageHeader title={p.player} />
      <div className="view-bar challenges-bar">
        <div className="challenges-bar-group">
          <Segmented label={tr('Set')} value={set} onChange={setSet} options={SETS} />
          {p.summary && (
            <span className="muted">
              {measure === 'rating' ? tr('Rating') : tr('Total')} <strong>{formatMeasure(measureOf(p.summary, measure, set), measure)}</strong> ·{' '}
              {tr('{played} / {total} played', { played: playedInSet(p.bests, list, set).played, total: playedInSet(p.bests, list, set).of })}
            </span>
          )}
        </div>
        <div className="challenges-bar-group">
          <MeasureSwitch value={measure} onChange={setMeasure} />
          <Segmented
            label={tr('Which entries count')}
            value={counting}
            onChange={choose}
            options={[
              { value: 'verified' as const, label: tr('Verified only') },
              ...(p.unproven > 0 ? [{ value: 'as-if' as const, label: tr('As if verified'), title: tr("Count {player}'s unproven entries as if they were verified", { player: p.player }) }] : []),
              { value: 'all' as const, label: tr('All entries') },
            ]}
          />
        </div>
      </div>
      {counting === 'as-if' && (
        <Note>
          <Tr
            text="<1>What if:</1> all {count} unproven entries of {player} count as verified, measured against the official records (which stay as they are), so a best above the record rates over 100%. Post the screenshots in Discord and add the links to make it official."
            parts={[(words) => <strong>{words}</strong>]}
            values={{ count: p.unproven, player: p.player }}
          />
        </Note>
      )}
      {p.summary === null ? (
        <Message>
          {tr('{player} has no verified entries yet.', { player: p.player })}{' '}
          <button type="button" className="btn-antique" onClick={() => choose('all')}>
            {tr('Show all entries')}
          </button>
        </Message>
      ) : (
        <Results player={p} summary={p.summary} list={list} set={set} measure={measure} />
      )}
    </>
  );
}

interface ResultsProps {
  player: ChallengePlayer;
  summary: ChallengePlayerSummary;
  list: ChallengeTile[];
  set: SetId;
  measure: Measure;
}

function Results({ player: p, summary, list, set, measure }: ResultsProps) {
  const bests = new Map(p.bests.map((b) => [b.challenge, b]));
  const groups = challengeSets(list).find((s) => s.id === set)?.groups ?? [];
  const zone = viewerZone();
  return (
    <>
      <div className="challenges-stats">
        <MetricGrid>
          <MetricCard label={measure === 'rating' ? tr('Rating') : tr('Total domination')} value={formatMeasure(measureOf(summary, measure), measure)} tone="gold" />
          <MetricCard label={tr('Records held')} value={summary.records} tone="gold" />
          <MetricCard label={tr('Challenges played')} value={`${summary.played} / ${list.length}`} tone="gold" />
          <MetricCard label={tr('Verified')} value={summary.verified} tone="gold" />
        </MetricGrid>
      </div>
      <p>
        <a className="btn-antique" href={compareHref(p.player)}>
          {tr('Compare with someone…')}
        </a>
      </p>
      <Panels>
        <Panel label={tr('Best on each challenge')}>
          <SetGrid
            groups={groups}
            cell={(c) => {
              const b = bests.get(c.id);
              if (b === undefined) return <span className="muted">—</span>;
              return (
                <span className={b.rank === 1 ? 'challenges-record' : undefined} title={measure === 'rating' ? tr('Domination {domination}', { domination: b.domination }) : tr('{percent}% of the record', { percent: Math.round(b.share) })}>
                  <strong>{measure === 'rating' ? `${Math.round(b.share)}%` : b.domination}</strong>{' '}
                  <span className="muted">
                    #{b.rank}/{b.entrants}
                  </span>
                  <ProofMark url={b.proof_url} />
                </span>
              );
            }}
          />
        </Panel>
        <PlayNext player={p} list={list} measure={measure} />
        <Panel id="latest" title={tr('Latest submissions')}>
          <ul className="challenges-latest">
            {p.recent.map((e, i) => {
              const c = list.find((x) => x.id === e.challenge);
              return (
                <li key={i}>
                  <span className="muted">{formatDate(e.entered_at, zone)}</span> — <a href={challengeHref(e.challenge)}>{c?.name ?? e.challenge}</a>{' '}
                  {c && <span className="muted">({setLabel(c.set)})</span>}: <strong>{e.domination}</strong>
                  {e.bugged && <BugTag />} <ProofLink url={e.proof_url} />
                </li>
              );
            })}
          </ul>
        </Panel>
      </Panels>
    </>
  );
}


/** PlayNext suggests records within reach and the lowest results, in the chosen measure. */
function PlayNext({ player: p, list, measure }: { player: ChallengePlayer; list: ChallengeTile[]; measure: Measure }) {
  const { closest, lowest } = playNext(p.bests, measure, 8);
  const unplayed = list.length - p.bests.length;
  if (closest.length === 0 && lowest.length === 0 && unplayed === 0) return null;
  const label = (b: ChallengePlayerBest) => {
    const c = list.find((x) => x.id === b.challenge);
    return (
      <>
        <a href={challengeHref(b.challenge)}>{c?.name ?? b.challenge}</a> {c && <span className="muted">({setLabel(c.set)})</span>}
      </>
    );
  };
  return (
    <Panel id="play-next" title={tr('What to play next')}>
      <div className="challenges-play-next">
        {closest.length > 0 && (
          <div>
            <h3 className="challenges-subhead">{tr('Records within reach')}</h3>
            <p className="muted">
              {measure === 'rating'
                ? tr("Where {player}'s best is closest to the record (in % of the record).", { player: p.player })
                : tr("Where {player}'s best is closest to the record (fewest points to beat it).", { player: p.player })}
            </p>
            <ScrollTable label={tr('Records within reach')}>
              <table className="leaderboard-table">
                <caption className="visually-hidden">{tr("The challenges where {player}'s best is closest to the record", { player: p.player })}</caption>
                <thead>
                  <tr>
                    <th scope="col">{tr('Challenge')}</th>
                    <th scope="col">{measure === 'rating' ? tr('Of the record') : tr('Best / record')}</th>
                    <th scope="col">{tr('To beat')}</th>
                  </tr>
                </thead>
                <tbody>
                  {closest.map((b) => (
                    <tr key={b.challenge}>
                      <td>{label(b)}</td>
                      <td className="num">{measure === 'rating' ? `${Math.round(b.share)}%` : `${b.domination}/${b.record}`}</td>
                      <td className="num muted" title={tr('Record: {record} by {player}', { record: b.record, player: b.record_holder })}>{tr('{score} to beat', { score: b.record - b.domination + 1 })}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </ScrollTable>
          </div>
        )}
        {(lowest.length > 0 || unplayed > 0) && (
          <div>
            <h3 className="challenges-subhead">{tr('Lowest results')}</h3>
            <p className="muted">
              {measure === 'rating' ? tr("Where {player}'s best is the lowest % of the record: the most rating to gain.", { player: p.player }) : tr("{player}'s lowest best dominations.", { player: p.player })}
            </p>
            {lowest.length > 0 && (
              <ScrollTable label={tr('Lowest results')}>
                <table className="leaderboard-table">
                  <caption className="visually-hidden">{tr("{player}'s lowest results", { player: p.player })}</caption>
                  <thead>
                    <tr>
                      <th scope="col">{tr('Challenge')}</th>
                      {measure === 'rating' && <th scope="col">{tr('Of the record')}</th>}
                      <th scope="col">{tr('Best / record')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {lowest.map((b) => (
                      <tr key={b.challenge}>
                        <td>{label(b)}</td>
                        {measure === 'rating' && <td className="num">{Math.round(b.share)}%</td>}
                        <td className={measure === 'rating' ? 'num muted' : 'num'} title={tr('Record by {player}', { player: b.record_holder })}>
                          {b.domination}/{b.record}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </ScrollTable>
            )}
            {unplayed > 0 && (
              <p className="muted">{tr('Plus {unplayed} not played yet, each counting as 0%.', { unplayed: counted(unplayed, 'challenge') })}</p>
            )}
          </div>
        )}
      </div>
    </Panel>
  );
}
