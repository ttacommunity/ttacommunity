/** A league season's tables, group by group: the top division open, the others folded, its players covered until the reader reveals them, and the group an address names open with its player singled out. */
import { useEffect, useRef } from 'react';
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import { seasonTables, type GroupTable, type TableRow } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { compareHref, MAX_COMPARED } from '../lib/compare';
import { placeLabel } from '../lib/catalogue-view';
import { byDivision, comparable } from '../lib/season-tables';
import MedalResult from './MedalResult';
import Placings, { PlacingsKey } from './Placings';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import { useKeptFound } from './useLoad';
import { useRevealed } from './useSpoilers';
import Message from './Message';
import { RevealButton, SpoilerButton } from './Spoilers';
import Waiting from './Waiting';
import './SeasonTables.css';

interface Props {
  apiUrl: string;
  run: number;
  slug: string;
  season: string;
  /** The group to open at, and the player to single out; '' for none. */
  group?: string;
  player?: string;
  /** Called once a season's tables first show, when there is no group to open at. */
  onLoaded?: () => void;
}

const MEDAL = { gold: '🥇', silver: '🥈', bronze: '🥉' } as const;
const PLACE = { gold: 1, silver: 2, bronze: 3 } as const;

/** SeasonTables loads a season's tables and shows them by division. */
export default function SeasonTables({ apiUrl, run, slug, season, group = '', player = '', onLoaded }: Props) {
  const load = useKeptFound(`${slug}/${season}`, () => seasonTables(apiUrl, run, slug, season));
  const told = useRef(false);
  const ready = load.kind === 'ready';
  useEffect(() => {
    if (!ready || told.current) return;
    told.current = true;
    onLoaded?.();
  }, [ready, onLoaded]);
  if (load.kind === 'missing') return <Message>{tr('No tables are recorded for this season.')}</Message>;
  if (load.kind !== 'ready') return <Waiting load={load} what="the tables" />;
  return (
    <div className="season-tables" key={load.data.season}>
      <div className="season-tables-intro">
        <p className="records-intro">
          {tr('Under each name, how many games they finished in each place:')} <PlacingsKey />
        </p>
        <SpoilerButton />
      </div>
      {byDivision(load.data.groups).map(({ division, groups }) => (
        <details key={division} open={groups.some((g) => g.top_division || g.name === group)}>
          <summary>
            {division === '' ? tr('Tiebreakers') : division} · {counted(groups.length, 'group')}
          </summary>
          <div className="season-tables-groups">
            {groups.map((g) => (
              <GroupStandings key={g.name} g={g} chosen={g.name === group} player={player} />
            ))}
          </div>
        </details>
      ))}
    </div>
  );
}

/** GroupStandings is one group's table, with the way to compare its players; chosen scrolls to it. */
function GroupStandings({ g, chosen, player }: { g: GroupTable; chosen: boolean; player: string }) {
  const players = comparable(g);
  const rows = useRevealed<number>();
  const section = useRef<HTMLElement>(null);
  useEffect(() => {
    if (chosen) section.current?.scrollIntoView({ block: 'center' });
  }, [chosen]);
  return (
    <section className="season-tables-group" ref={section}>
      <div className="season-tables-head">
        <h4>
          {g.name} {!g.finished && <span className={statusClass('good')}>{tr('Running')}</span>}
        </h4>
        {players.length > 1 && players.length <= MAX_COMPARED && (
          <a className="btn-antique btn-compact" href={compareHref({ players })}>
            {tr('Compare this group')}
          </a>
        )}
      </div>
      <ScrollTable label={g.name}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('Final table of {group}', { group: g.name })}</caption>
          <thead>
            <tr>
              <th scope="col">#</th>
              <th scope="col">{tr('Player')}</th>
              <th scope="col" className="col-num">
                <span className="label-full">{tr('Points')}</span>
                <span className="label-short">{tr('Pts')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {g.players.map((p, i) => (
              <PlayerRow key={`${p.name} ${i}`} p={p} chosen={p.name.toLowerCase() === player.toLowerCase()} shown={rows.isShown(i)} onReveal={() => rows.toggle(i)} />
            ))}
          </tbody>
        </table>
      </ScrollTable>
    </section>
  );
}

/** PlayerRow is a player's line. Covered, it gives only the place, until revealed; the one the address singles out never is. */
function PlayerRow({ p, chosen, shown, onReveal }: { p: TableRow; chosen: boolean; shown: boolean; onReveal: () => void }) {
  if (!shown && !chosen) {
    return (
      <tr className="season-tables-covered">
        <td>{placeOf(p)}</td>
        <td colSpan={2}>
          <RevealButton shown={false} what="player" onToggle={onReveal} />
        </td>
      </tr>
    );
  }
  return (
    <tr className={chosen ? 'row-chosen' : undefined}>
      <td>{placeOf(p)}</td>
      <td>
        <PlayerLink name={p.name} />
        {p.games > 0 && (
          <div>
            <Placings totals={{ placings: p.placings, tableSize: p.table_size }} />
          </div>
        )}
      </td>
      <td className="cell-num">{p.place === null ? '—' : p.points}</td>
    </tr>
  );
}

/** placeOf shows a medal on the season's podium, else the place in the group, or a dash. */
function placeOf(p: TableRow) {
  if (p.medal === null) return p.place ?? '—';
  return (
    <MedalResult medal={p.medal}>
      <span aria-hidden="true">{MEDAL[p.medal]}</span>
      <span className="visually-hidden">{placeLabel(PLACE[p.medal])}</span>
    </MedalResult>
  );
}
