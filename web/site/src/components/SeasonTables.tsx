/** A season's tables, group by group: a league's by division, the top one open; a tournament's that adds points up a stage at a time, with a search for a player. Players are covered until the reader reveals them, and the group an address names opens with its player singled out. */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import { seasonTables, type GroupTable, type SeasonTables as Tables, type TableRow } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { formatDay } from '@ttac/shared/time';
import { compareHref, MAX_COMPARED } from '../lib/compare';
import { tableTitle, byDivision, comparable, groupsOf, homeGroup, linesOf, LONG, matches as found } from '../lib/season-tables';
import { shownRows } from '../lib/show-all';
import FindMe, { useMyPlayer, useOwnRow, type RowRef } from './FindMe';
import Placings, { PlacingsKey } from './Placings';
import PlaceMark from './PlaceMark';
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
import TeamTables from './TeamTables';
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

/** SeasonTables loads a season's tables and shows them by division. */
export default function SeasonTables({ apiUrl, run, slug, season, lastGame, stageWord, group = '', player = '', onLoaded }: Props) {
  const [stage, setStage] = useState<string>();
  const load = useKeptFound(`${slug}/${season}/${stage ?? ''}`, () => seasonTables(apiUrl, run, slug, season, stage));
  const me = useMyPlayer(apiUrl);
  const told = useRef(false);
  const ready = load.kind === 'ready';
  useEffect(() => {
    if (!ready || told.current) return;
    told.current = true;
    onLoaded?.();
  }, [ready, onLoaded]);
  if (load.kind === 'missing') return <Message>{tr('No tables are recorded for this season.')}</Message>;
  if (load.kind !== 'ready') return <Waiting load={load} what="the tables" />;
  if (load.data.teams.length > 0) return <TeamTables key={load.data.season} tables={load.data} stageWord={stageWord} onStage={setStage} asked={player} />;
  return (
    <div className="season-tables" key={load.data.season}>
      {load.data.stages.length > 0 ? <StageTables tables={load.data} stageWord={stageWord} onStage={setStage} asked={player} lastGame={lastGame} me={me} /> : <Divisions groups={load.data.groups} group={group} player={player} me={me} />}
    </div>
  );
}

/** Intro says what the figures under a name are, with the spoiler button and any others beside it. */
function Intro({ children }: { children?: ReactNode }) {
  return (
    <div className="season-tables-intro">
      <p className="records-intro">
        {tr('Under each name, how many games they finished in each place:')} <PlacingsKey />
      </p>
      {children}
      <SpoilerButton />
    </div>
  );
}

/** Mine is the reader's own row in a group: their name, the ref for it, and how many times they asked for it. */
type Mine = { name: string; row: RowRef; asks: number };

/** useMine finds the reader in the groups shown: the group with their row, which alone gets it, once they press the button. */
function useMine(groups: GroupTable[], me: string | null) {
  const { row, find } = useOwnRow();
  const [sought, setSought] = useState<{ groups: GroupTable[]; asks: number }>({ groups: [], asks: 0 });
  const home = me === null ? null : homeGroup(groups, me);
  const asked = sought.groups === groups;
  return {
    home,
    find: () => {
      setSought({ groups, asks: sought.asks + 1 });
      if (home !== null) find();
    },
    note: asked && home === null ? tr('You are not in these tables.') : undefined,
    in: (g: GroupTable): Mine | undefined => (asked && me !== null && g === home ? { name: me, row, asks: sought.asks } : undefined),
  };
}

/** StageTables is one stage's groups, the stage chosen in a bar with the search that narrows them, which stays from stage to stage. */
function StageTables({ tables, stageWord, onStage, asked, lastGame, me }: { tables: Tables; stageWord: string; onStage: (stage: string) => void; asked: string; lastGame: string | null; me: string | null }) {
  const [search, setSearch] = useState(asked);
  const [expanded, setExpanded] = useState(false);
  const groups = groupsOf(tables.groups, search);
  const mine = useMine(tables.groups, me);
  const findMe = () => {
    if (mine.home !== null) {
      setSearch('');
      if (!shownRows(tables.groups, expanded).includes(mine.home)) setExpanded(true);
    }
    mine.find();
  };
  const names = tables.groups.flatMap(comparable).map((name) => ({ name }));
  return (
    <>
      <Intro />
      <ViewBar
        actions={
          <>
            <PlayerSearch players={names} value={search} onChange={setSearch} />
            <FindMe player={me} onFind={findMe} note={mine.note} />
          </>
        }
      >
        {tables.stages.length > 1 && <SeasonPick id="tables-stage" seasons={tables.stages.map((label) => ({ label }))} value={tables.stage} word={stageWord} inBar onChange={onStage} />}
      </ViewBar>
      {lastGame !== null && tables.groups.some((g) => !g.finished) && <p className="records-intro">{tr('Still being played: this counts the games finished up to {day}.', { day: formatDay(lastGame) })}</p>}
      {groups.length === 0 && <Message>{tr('{player} is not in these tables.', { player: search.trim() })}</Message>}
      <div className="season-tables-groups">
        {shownRows(groups, expanded).map((g) => (
          <GroupStandings key={`${tables.stage} ${tables.groups.indexOf(g)}`} g={g} title={tableTitle(g.name, tables.stage, tables.season)} chosen={false} mine={mine.in(g)} search={search.trim()} places={tables.places} matches={tables.ranked_by === 'matches'} />
        ))}
      </div>
      <ShowAll total={groups.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
    </>
  );
}

/** Divisions is a league's groups, a fold a division. */
function Divisions({ groups: all, group, player, me }: { groups: GroupTable[]; group: string; player: string; me: string | null }) {
  const mine = useMine(all, me);
  return (
    <>
      <Intro>
        <FindMe player={me} onFind={mine.find} note={mine.note} />
      </Intro>
      {byDivision(all).map(({ division, groups }) => (
        <details key={division} open={groups.some((g) => g.top_division || g.name === group)}>
          <summary>
            {division === '' ? tr('Tiebreakers') : division} · {counted(groups.length, 'group')}
          </summary>
          <div className="season-tables-groups">
            {groups.map((g) => (
              <GroupStandings key={g.name} g={g} chosen={g.name === group} player={player} mine={mine.in(g)} />
            ))}
          </div>
        </details>
      ))}
    </>
  );
}

const STANDING = { through: 'Through', contending: 'Playing for a place', out: 'Out', final: 'Played in the final', rounds: 'By points over the rounds' } as const;

/** GroupStandings is one group's table, with the way to compare its players; chosen scrolls to it, player is singled out, mine is the reader's own row once they ask for it, and search leaves only the players it finds, uncovered. title names one with no name; places is where a pool's places end, and matches whether points are matches won. */
function GroupStandings({ g, title = g.name, chosen, player = '', mine, search = '', places = null, matches = false }: { g: GroupTable; title?: string; chosen: boolean; player?: string; mine?: Mine; search?: string; places?: number | null; matches?: boolean }) {
  const [expanded, setExpanded] = useState(false);
  const players = comparable(g);
  const total = g.players.filter((p) => found(p, search)).length;
  const rows = useRevealed<number>();
  const section = useRef<HTMLElement>(null);
  const isMine = (p: TableRow) => mine !== undefined && p.name.toLowerCase() === mine.name.toLowerCase();
  const asks = mine?.asks;
  useEffect(() => {
    if (asks !== undefined) setExpanded(true);
  }, [asks]);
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
                <PlayerRow key={line.at} p={line.player} found={isMine(line.player) ? mine?.row : undefined} chosen={isMine(line.player) || line.player.name.toLowerCase() === player.toLowerCase()} shown={search !== '' || rows.isShown(line.at)} onReveal={() => rows.toggle(line.at)} />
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

/** PlayerRow is a player's line. Covered, it gives only the place, until revealed; the one singled out never is. found goes on the reader's own row. */
function PlayerRow({ p, found: own, chosen, shown, onReveal }: { p: TableRow; found?: RowRef; chosen: boolean; shown: boolean; onReveal: () => void }) {
  if (!shown && !chosen) {
    return (
      <tr className="season-tables-covered">
        <td><PlaceMark place={p.place} medal={p.medal} /></td>
        <td colSpan={2}>
          <RevealButton shown={false} what="player" onToggle={onReveal} />
        </td>
      </tr>
    );
  }
  return (
    <tr ref={own} className={own !== undefined ? 'row-chosen jump-highlight' : chosen ? 'row-chosen' : undefined}>
      <td><PlaceMark place={p.place} medal={p.medal} /></td>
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
