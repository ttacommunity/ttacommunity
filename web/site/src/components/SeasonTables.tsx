/** A season's tables, group by group: a league's by division, the top one open; a tournament's that adds points up a stage at a time, with a search for a player. Players are covered until the reader reveals them, and the group an address names opens with its player singled out. */
import { useEffect, useRef, useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import { seasonTables, type GroupTable, type SeasonTables as Tables, type TableRow } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { formatDay } from '@ttac/shared/time';
import { compareHref, MAX_COMPARED } from '../lib/compare';
import { placeLabel } from '../lib/catalogue-view';
import { tableTitle, byDivision, comparable, groupsOf, linesOf, LONG, matches as found } from '../lib/season-tables';
import { shownRows } from '../lib/show-all';
import MedalResult from './MedalResult';
import Placings, { PlacingsKey } from './Placings';
import PlayerLink from './PlayerLink';
import PlayerSearch from './PlayerSearch';
import ScrollTable from './ScrollTable';
import SeasonPick from './SeasonPick';
import ShowAll from './ShowAll';
import { useKeptFound } from './useLoad';
import { useRevealed } from './useSpoilers';
import Message from './Message';
import ViewBar from './ViewBar';
import { RevealButton, SpoilerButton } from './Spoilers';
import Waiting from './Waiting';
import './SeasonTables.css';

interface Props {
  apiUrl: string;
  run: number;
  slug: string;
  season: string;
  /** The day of the season's last game counted, for a table still running. */
  lastGame: string | null;
  /** The tournament's word for a stage. */
  stageWord: string;
  /** The group to open at, and the player to single out; '' for none. */
  group?: string;
  player?: string;
  /** Called once a season's tables first show, when there is no group to open at. */
  onLoaded?: () => void;
}

const MEDAL = { gold: '🥇', silver: '🥈', bronze: '🥉' } as const;
const PLACE = { gold: 1, silver: 2, bronze: 3 } as const;

/** SeasonTables loads a season's tables and shows them by division. */
export default function SeasonTables({ apiUrl, run, slug, season, lastGame, stageWord, group = '', player = '', onLoaded }: Props) {
  const [stage, setStage] = useState<string>();
  const load = useKeptFound(`${slug}/${season}/${stage ?? ''}`, () => seasonTables(apiUrl, run, slug, season, stage));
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
      {load.data.stages.length > 0 ? <StageTables tables={load.data} stageWord={stageWord} onStage={setStage} asked={player} lastGame={lastGame} /> : <Divisions groups={load.data.groups} group={group} player={player} />}
    </div>
  );
}

/** StageTables is one stage's groups, the stage chosen in a bar with the search that narrows them, which stays from stage to stage. */
function StageTables({ tables, stageWord, onStage, asked, lastGame }: { tables: Tables; stageWord: string; onStage: (stage: string) => void; asked: string; lastGame: string | null }) {
  const [search, setSearch] = useState(asked);
  const [expanded, setExpanded] = useState(false);
  const groups = groupsOf(tables.groups, search);
  const names = tables.groups.flatMap(comparable).map((name) => ({ name }));
  return (
    <>
      <ViewBar actions={<PlayerSearch players={names} value={search} onChange={setSearch} />}>
        {tables.stages.length > 1 && <SeasonPick id="tables-stage" seasons={tables.stages.map((label) => ({ label }))} value={tables.stage} word={stageWord} inBar onChange={onStage} />}
      </ViewBar>
      {lastGame !== null && tables.groups.some((g) => !g.finished) && <p className="records-intro">{tr('Still being played: this counts the games finished up to {day}.', { day: formatDay(lastGame) })}</p>}
      {groups.length === 0 && <Message>{tr('{player} is not in these tables.', { player: search.trim() })}</Message>}
      <div className="season-tables-groups">
        {shownRows(groups, expanded).map((g) => (
          <GroupStandings key={`${tables.stage} ${tables.groups.indexOf(g)}`} g={g} title={tableTitle(g.name, tables.stage, tables.season)} chosen={false} search={search.trim()} places={tables.places} matches={tables.ranked_by === 'matches'} />
        ))}
      </div>
      <ShowAll total={groups.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
    </>
  );
}

/** Divisions is a league's groups, a fold a division. */
function Divisions({ groups: all, group, player }: { groups: GroupTable[]; group: string; player: string }) {
  return (
    <>
      {byDivision(all).map(({ division, groups }) => (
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
    </>
  );
}

const STANDING = { through: 'Through', contending: 'Playing for a place', out: 'Out', final: 'Played in the final', rounds: 'By points over the rounds' } as const;

/** GroupStandings is one group's table, with the way to compare its players; chosen scrolls to it, player is singled out, and search leaves only the players it finds, uncovered. title names one with no name; places is where a pool's places end, and matches whether points are matches won. */
function GroupStandings({ g, title = g.name, chosen, player = '', search = '', places = null, matches = false }: { g: GroupTable; title?: string; chosen: boolean; player?: string; search?: string; places?: number | null; matches?: boolean }) {
  const [expanded, setExpanded] = useState(false);
  const players = comparable(g);
  const total = g.players.filter((p) => found(p, search)).length;
  const rows = useRevealed<number>();
  const section = useRef<HTMLElement>(null);
  useEffect(() => {
    if (chosen) section.current?.scrollIntoView({ block: 'center' });
  }, [chosen]);
  return (
    <section className="season-tables-group" ref={section}>
      <div className="season-tables-head">
        <h4>
          {title} {!g.finished && <span className={statusClass('good')}>{tr('Running')}</span>}
        </h4>
        {players.length > 1 && players.length <= MAX_COMPARED && (
          <a className="btn-antique btn-compact" href={compareHref({ players })}>
            {tr('Compare this group')}
          </a>
        )}
      </div>
      <ScrollTable label={title}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('Final table of {group}', { group: title })}</caption>
          <thead>
            <tr>
              <th scope="col">#</th>
              <th scope="col">{tr('Player')}</th>
              <th scope="col" className="col-num">
                <span className="label-full">{matches ? tr('Matches won') : tr('Points')}</span>
                <span className="label-short">{matches ? tr('Won') : tr('Pts')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {linesOf(g.players, { places, expanded, search }).map((line) =>
              line.kind === 'player' ? (
                <PlayerRow key={line.at} p={line.player} chosen={line.player.name.toLowerCase() === player.toLowerCase()} shown={search !== '' || rows.isShown(line.at)} onReveal={() => rows.toggle(line.at)} />
              ) : (
                <tr key={line.kind === 'standing' ? line.standing : 'places'} className="season-tables-break">
                  <th scope="rowgroup" colSpan={3}>
                    {line.kind === 'standing' ? tr(STANDING[line.standing]) : tr('The {places} places end here', { places: line.places })}
                  </th>
                </tr>
              ),
            )}
          </tbody>
        </table>
      </ScrollTable>
      {total > LONG && <ShowAll total={total} expanded={expanded} onToggle={() => setExpanded(!expanded)} />}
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
