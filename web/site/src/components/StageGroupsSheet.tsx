/** A sheet listing the groups of one stage of a tournament's season: how far each has got, and its players. */
import { tr } from '@ttac/shared/i18n';
import { useRef } from 'react';
import Sheet from '@ttac/shared/Sheet';
import { stageGroups } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { count, counted } from '@ttac/shared/numbers';
import { stateLabel, stateTone, statusLine } from '../lib/progress';
import PlayerLink from './PlayerLink';
import HelpButton from './HelpButton';
import ScrollTable from './ScrollTable';
import Waiting from './Waiting';
import { useLoad } from './useLoad';

interface Props {
  apiUrl: string;
  run: number;
  slug: string;
  season: string;
  stage: string;
  /** The sheet's heading: the stage, in the tournament's words. */
  title: string;
  /** What the sheet says above the groups. */
  lines: string[];
  opener: HTMLElement;
  onClose: () => void;
}

/** StageGroupsSheet loads the stage's groups when opened and lists them in a table. */
export default function StageGroupsSheet({ apiUrl, run, slug, season, stage, title, lines, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const load = useLoad(`${slug}/${season}/${stage}`, () => stageGroups(apiUrl, run, slug, season, stage));
  return (
    <Sheet dialog={dialog} id="stage-groups" title={title} opener={opener} onClose={onClose} holds="table">
      <div className="sheet-body">
        {lines.map((line) => (
          <p key={line}>{line}</p>
        ))}
        {load.kind !== 'ready' ? (
          <Waiting load={load} what="these groups" />
        ) : (
          <ScrollTable label={tr('Groups')}>
          <table className="leaderboard-table trophy-table">
            <caption className="records-intro">{tr('{groups}, as CGE lists them', { groups: counted(load.data.groups.length, 'group') })}</caption>
            <thead>
              <tr>
                <th>{tr('Group')}</th>
                <th>{tr('Status')}</th>
                <th className="col-num">{tr('Players')}</th>
              </tr>
            </thead>
            <tbody>
              {load.data.groups.map((g, n) => (
                <tr key={g.name}>
                  <td className="cell-nowrap">{g.name}</td>
                  <td className="cell-nowrap">
                    {g.progress === null ? <span className="cell-muted">—</span> : <span className={statusClass(stateTone(g.progress.state))}>{stateLabel(g.progress.state)}</span>}{' '}
                    <HelpButton label={tr('More about {name}', { name: g.name })} title={`${g.name}, ${title}`} id={`stage-group-${n}`}>
                      {g.progress !== null && <p>{statusLine(stateLabel(g.progress.state), g.progress)}</p>}
                      {g.players.length === 0 ? (
                        <p>{g.player_count > 0 ? tr('{players}: too many to name here.', { players: counted(g.player_count, 'player') }) : `${counted(0, 'player')}.`}</p>
                      ) : (
                        <p>
                          {g.players.map((name, i) => (
                            <span key={`${name}-${i}`}>
                              {i > 0 && ' · '}
                              <PlayerLink name={name} quiet />
                            </span>
                          ))}
                        </p>
                      )}
                    </HelpButton>
                  </td>
                  <td className="cell-num">{count(g.player_count)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          </ScrollTable>
        )}
      </div>
    </Sheet>
  );
}
