/** The challenges' highscores: every challenge's record by set as cards or a compact grid, the totals of each scope, and the most records held. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useState } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { challengeHighscores, type Challenge, type ChallengeScope } from '@ttac/shared/ratings';
import { downloadUrls } from '../lib/challenge-download';
import { challengeHref, challengePicture, challengeSets, formatMeasure, groupPicture, scopeLeaders, type Measure, type SetId } from '../lib/challenges';
import { ChallengePlayerLink, Difficulty, MeasureSwitch, ProofMark, SetGrid, useChoice, VerifiedSwitch } from './ChallengeParts';
import { useKeptLoad } from './useLoad';
import Waiting from './Waiting';
import Panel from './Panel';
import Panels from './Panels';
import Inset from '@ttac/shared/Inset';
import Tile, { TileLink } from './Tile';
import PageHeader from '@ttac/shared/PageHeader';
import ScrollTable from './ScrollTable';
import { counted } from '@ttac/shared/numbers';

const SETS: { value: SetId; label: string }[] = [
  { value: 'original', label: tr('Original') },
  { value: 'expansion', label: tr('Expansion') },
  { value: 'mix', label: tr('Random Mix') },
];

/** ChallengesHighscores loads the highscores for the chosen entries and shows them. */
export default function ChallengesHighscores({ apiUrl }: { apiUrl: string }) {
  const [verified, setVerified] = useChoice('verified');
  const [measure, setMeasure] = useChoice('measure');
  const [view, setView] = useChoice('view');
  const [set, setSet] = useState<SetId>('mix');
  const load = useKeptLoad(`highscores-${verified}`, () => challengeHighscores(apiUrl, verified === 'verified'));

  return (
    <>
      <PageHeader
        title={tr('Domination Highscores')}
        subtitle={
          <>
            {tr('Domination is your final score minus the score of the second-place player.')}{' '}
            {verified === 'verified' ? tr('Official records: only entries with a linked Discord proof count.') : tr('All entries, including ones without proof.')}{' '}
            <a href="/challenges/submit/">{tr('Submit your domination')} →</a>
          </>
        }
      />

      <div className="view-bar challenges-bar">
        <div className="challenges-bar-group">
          <Segmented label={tr('Set')} value={set} onChange={setSet} options={SETS} />
          <Segmented
            label={tr('View')}
            value={view}
            onChange={setView}
            options={[
              { value: 'cards', label: tr('Cards') },
              { value: 'compact', label: tr('Compact') },
            ]}
          />
        </div>
        <div className="challenges-bar-group">
          <MeasureSwitch value={measure} onChange={setMeasure} />
          <VerifiedSwitch value={verified} onChange={setVerified} />
        </div>
      </div>

      {load.kind !== 'ready' ? (
        <Waiting load={load} what="the highscores" />
      ) : (
        <>
          <Highscores challenges={load.data.challenges} scopes={load.data.scopes} holders={load.data.record_holders} set={set} measure={measure} view={view} />
          <Download apiUrl={apiUrl} />
        </>
      )}
    </>
  );
}

interface Props {
  challenges: Challenge[];
  scopes: ChallengeScope[];
  holders: { player: string; records: number }[];
  set: SetId;
  measure: Measure;
  view: 'cards' | 'compact';
}

function Highscores({ challenges, scopes, holders, set, measure, view }: Props) {
  const scopeOf = (s: string, group = '') => scopes.find((x) => x.set === s && x.group === group);
  const groups = challengeSets(challenges).find((s) => s.id === set)?.groups ?? [];
  const setScope = scopeOf(set);
  const totals = [...SETS.map((s) => ({ label: s.label, scope: scopeOf(s.value) })), { label: tr('Everything'), scope: scopeOf('all') }];

  return (
    <Panels>
      {setScope && (
        <Inset form="figures">
          <TotalsLine scope={setScope} measure={measure} />
        </Inset>
      )}

      {view === 'compact' ? (
        <Panel label={tr('Challenges by group')}>
          <SetGrid
            groups={groups}
            label={(_cs, group) => {
              const scope = scopeOf(set, group);
              const best = scope && scopeLeaders(scope, measure)[0];
              return (
                scope && (
                  <>
                    <div className="muted">{tr('Pooled {score}', { score: scope.pooled })}</div>
                    {best && (
                      <div className="muted">
                        Best {formatMeasure(measure === 'rating' ? best.rating : best.total, measure)} {best.player}
                      </div>
                    )}
                  </>
                )
              );
            }}
            cell={(c) => (
              <>
                <Holder challenge={c} />
                <div className="muted">
                  {c.players}P · {counted(c.entrants, 'player')}
                </div>
              </>
            )}
          />
        </Panel>
      ) : (
        groups.map((g) => {
          const scope = scopeOf(set, g.id);
          return (
            <Panel
              key={g.id}
              id={`group-${g.id}`}
              title={g.label}
              aside={scope && <TotalsLine scope={scope} measure={measure} />}
              art={groupPicture(g.id)}
            >
              <div className="challenges-cards">
                {g.challenges.map((c) => (
                  <Tile key={c.id} picture={<img className="challenges-tile-img" src={challengePicture(c.id)} alt="" loading="lazy" width={340} height={284} />}>
                    <div className="challenges-tile-body">
                      <TileLink href={challengeHref(c.id)}>
                        <span className="challenges-tile-title">{c.name}</span>
                      </TileLink>
                      <div className="challenges-tile-meta">
                        {c.players}P <Difficulty value={c.difficulty} /> <span className="muted">{counted(c.entrants, 'player')}</span>
                      </div>
                      <div className="challenges-tile-record">
                        <Holder challenge={c} />
                      </div>
                    </div>
                  </Tile>
                ))}
              </div>
            </Panel>
          );
        })
      )}

      <Panel id="challenges-totals" title={tr('Totals')}>
        <p className="challenges-lead">
          <Tr
            text={
              measure === 'rating'
                ? '<1>Pooled</1> adds up the record of every challenge, as if all players formed one team. <2>Best single player</2> ranks players by rating: each best as a percentage of the record, averaged over the challenges in scope.'
                : '<1>Pooled</1> adds up the record of every challenge, as if all players formed one team. <2>Best single player</2> ranks players by the sum of their own best dominations.'
            }
            parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]}
          />
        </p>
        <ScrollTable label={tr('Highscores')}>
          <table className="leaderboard-table">
            <caption className="visually-hidden">{tr('The pooled record and the best single player, for each set and all together')}</caption>
            <thead>
              <tr>
                <th scope="col">{tr('Scope')}</th>
                <th scope="col" className="num">
                  {tr('Pooled')}
                </th>
                <th scope="col" className="num">
                  {tr('Records set')}
                </th>
                <th scope="col">{tr('Best single player')}</th>
                <th scope="col">{tr('Runners-up')}</th>
              </tr>
            </thead>
            <tbody>
              {totals.map(
                ({ label, scope }) =>
                  scope && (
                    <tr key={label}>
                      <th scope="row">{label}</th>
                      <td className="num">{scope.pooled}</td>
                      <td className="num">
                        {scope.covered}/{scope.size}
                      </td>
                      <td>
                        <Leader scope={scope} measure={measure} />
                      </td>
                      <td>
                        {scopeLeaders(scope, measure)
                          .slice(1)
                          .map((p, i) => (
                            <span key={p.player}>
                              {i > 0 && ', '}
                              <ChallengePlayerLink name={p.player} />{' '}
                              <span className="muted">{formatMeasure(measure === 'rating' ? p.rating : p.total, measure)}</span>
                            </span>
                          ))}
                      </td>
                    </tr>
                  ),
              )}
            </tbody>
          </table>
        </ScrollTable>
      </Panel>

      <Panel id="challenges-holders" title={tr('Most records held')}>
        {holders.length === 0 ? (
          <p className="muted">{tr('No records yet.')}</p>
        ) : (
          <ol className="challenges-podium">
            {holders.map((h) => (
              <li key={h.player}>
                <ChallengePlayerLink name={h.player} /> <span className="muted">— {counted(h.records, 'record')}</span>
              </li>
            ))}
          </ol>
        )}
      </Panel>
    </Panels>
  );
}

/** Holder is a challenge's record and who holds it. */
function Holder({ challenge: c }: { challenge: Challenge }) {
  if (c.record === null) return <span className="muted">{tr('No entry yet')}</span>;
  return (
    <span className="challenges-holder">
      <strong className="challenges-score">{c.record.domination}</strong> <ChallengePlayerLink name={c.record.player} /> <ProofMark url={c.record.proof_url} />
    </span>
  );
}

/** Leader is a scope's best player and how many of its challenges they played. */
function Leader({ scope, measure }: { scope: ChallengeScope; measure: Measure }) {
  const best = scopeLeaders(scope, measure)[0];
  if (best === undefined) return <span className="muted">—</span>;
  return (
    <>
      <strong>{formatMeasure(measure === 'rating' ? best.rating : best.total, measure)}</strong> <ChallengePlayerLink name={best.player} />{' '}
      <span className="muted">{tr('({played}/{size} played)', { played: best.played, size: scope.size })}</span>
    </>
  );
}

/** TotalsLine is a scope's pooled record and best player in one line. */
function TotalsLine({ scope, measure }: { scope: ChallengeScope; measure: Measure }) {
  const best = scopeLeaders(scope, measure)[0];
  return (
    <span className="challenges-totals-line">
      <span title={tr('Every record here added up: what all players together have achieved')}>
        {tr('Pooled')} <strong>{scope.pooled}</strong>
        {scope.covered < scope.size && (
          <span className="muted">
            {' '}
            ({scope.covered}/{scope.size})
          </span>
        )}
      </span>
      {best && (
        <span title={measure === 'rating' ? tr('Highest rating here') : tr("Highest sum of one player's own bests here")}>
          {tr('Best player')} <strong>{formatMeasure(measure === 'rating' ? best.rating : best.total, measure)}</strong> <ChallengePlayerLink name={best.player} />
        </span>
      )}
    </span>
  );
}

/** Download offers every entry as a file the API serves: CSV for spreadsheets, or JSON. */
function Download({ apiUrl }: { apiUrl: string }) {
  const urls = downloadUrls(apiUrl);
  return (
    <p className="challenges-download"><Tr text="Download all data: <1>CSV (Excel)</1> <2>JSON</2>" parts={[(words) => <a href={urls.csv} className="btn-antique download" download title={tr('Download every entry as a CSV file')}>{words}</a>, (words) => <a href={urls.json} className="btn-antique download" download title={tr('Download every entry as JSON')}>{words}</a>]} /></p>
  );
}
