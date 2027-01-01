/** A season's groups: a league's by division, the top one open; any other's a stage at a time, with a search for a player. A group whose points add up shows its table, its players covered until the reader reveals them; any other shows its games. The group an address names opens with its player singled out. */
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import { seasonTables, type GroupTable, type SeasonTables as Tables, type TableRow } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { formatDay } from '@ttac/shared/time';
import { cardsOf, cardTitle, comparableIn, findCards, homeCard, statusCounts, type GameCard } from '../lib/game-groups';
import { tableTitle, type TablesView, byDivision, comparable, groupsOf, homeGroup, linesOf, LONG, matches as found } from '../lib/season-tables';
import { shownRows } from '../lib/show-all';
import GameCardTable from './GameCardTable';
import GroupHead from './GroupHead';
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
  /** What the address asks for in this season. */
  asked?: TablesView;
  /** Called once a season's tables first show, when there is no group to open at. */
  onLoaded?: () => void;
}

/** SeasonTables loads a season's groups and shows them by division, or a stage at a time. */
export default function SeasonTables({ apiUrl, run, slug, season, lastGame, stageWord, asked, onLoaded }: Props) {
  const { group = '', player = '' } = asked ?? {};
  const [stage, setStage] = useState(asked?.stage);
  const load = useKeptFound(`${slug}/${season}/${stage ?? ''}`, () => seasonTables(apiUrl, run, slug, season, stage));
  const me = useMyPlayer(apiUrl);
  const told = useRef(false);
  const ready = load.kind === 'ready';
  useEffect(() => {
    if (!ready || told.current) return;
    told.current = true;
    onLoaded?.();
  }, [ready, onLoaded]);
  if (load.kind === 'missing') return <Message>{tr('No groups are recorded for this season.')}</Message>;
  if (load.kind !== 'ready') return <Waiting load={load} what="these groups" />;
  if (load.data.teams.length > 0) return <TeamTables key={load.data.season} tables={load.data} stageWord={stageWord} onStage={setStage} asked={player} me={me} />;
  return (
    <div className="season-tables" key={load.data.season}>
      {load.data.groups.some((g) => g.division !== '') ? <Divisions tables={load.data} stageWord={stageWord} onStage={setStage} group={group} player={player} me={me} /> : <StageGroups tables={load.data} stageWord={stageWord} onStage={setStage} asked={player} lastGame={lastGame} me={me} />}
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

/** Mine is a player's own row in a group: their name, the ref for it, and how many times it was asked for. */
type Mine = { name: string; row: RowRef; asks: number };

/** useMine finds a player's own row in the groups shown: the reader's once they press the button, or that of the player the address names ('' for none) as soon as it opens. */
function useMine(tables: Tables, cards: GameCard[], me: string | null, named: string) {
  const { row, find } = useOwnRow();
  const [sought, setSought] = useState<{ tables: Tables; name: string; asks: number } | null>(named === '' ? null : { tables, name: named, asks: 0 });
  const homeOf = (name: string) => homeGroup(tables.groups, name) ?? homeCard(cards, name) ?? null;
  const asked = sought?.tables === tables ? sought : null;
  const home = asked === null ? null : homeOf(asked.name);
  useEffect(() => {
    if (named !== '') find();
  }, [named, find]);
  const missing = asked !== null && home === null;
  return {
    homeOf,
    find: (name: string) => {
      setSought({ tables, name, asks: (sought?.asks ?? 0) + 1 });
      if (homeOf(name) !== null) find();
    },
    note: missing && asked.asks > 0 ? tr('You are not in these groups.') : undefined,
    missing: missing && asked.asks === 0 ? asked.name : null,
    in: (g: GroupTable | GameCard): Mine | undefined => (asked !== null && g === home ? { name: asked.name, row, asks: asked.asks } : undefined),
  };
}

/** NotHere says the player an address names is in none of the groups shown. */
function NotHere({ name }: { name: string | null }) {
  return name === null ? null : <Message form="inline">{tr('{player} is not in these groups.', { player: name })}</Message>;
}

/** Shown is a group of a stage as the page lists it: by its table, or by a card of its games. */
type Shown = { table: GroupTable } | { card: GameCard };

/** StageGroups is one stage's groups, the stage chosen in a bar with the search that narrows them, which stays from stage to stage. */
function StageGroups({ tables, stageWord, onStage, asked, lastGame, me }: { tables: Tables; stageWord: string; onStage: (stage: string) => void; asked: string; lastGame: string | null; me: string | null }) {
  const [search, setSearch] = useState('');
  const cards = useMemo(() => cardsOf(tables.game_groups), [tables]);
  const narrowed = (text: string): Shown[] => [...groupsOf(tables.groups, text).map((table) => ({ table })), ...findCards(cards, text).map((card) => ({ card }))];
  const shown = narrowed(search);
  const mine = useMine(tables, cards, me, asked);
  const beyondFirst = (name: string) => {
    const home = mine.homeOf(name);
    return home !== null && !shownRows(narrowed(''), false).some((x) => home === ('table' in x ? x.table : x.card));
  };
  const [expanded, setExpanded] = useState(() => asked !== '' && beyondFirst(asked));
  const findMe = () => {
    if (me === null) return;
    if (mine.homeOf(me) !== null) setSearch('');
    if (beyondFirst(me)) setExpanded(true);
    mine.find(me);
  };
  const names = [...new Set([...tables.groups.flatMap(comparable), ...cards.flatMap(comparableIn)])].map((name) => ({ name }));
  const statuses = [...tables.groups.map((g) => (g.finished ? ('finished' as const) : ('running' as const))), ...tables.game_groups.map((g) => g.status)];
  const title = (x: Shown) => ('table' in x ? tableTitle(x.table.name, tables.stage, tables.season) : cardTitle(x.card, tables.stage, tables.season));
  return (
    <>
      {tables.groups.length > 0 && <Intro />}
      <ViewBar
        actions={
          <>
            <PlayerSearch players={names} value={search} onChange={setSearch} />
            <FindMe player={me} onFind={findMe} note={mine.note} />
          </>
        }
      >
        <StagePick tables={tables} word={stageWord} onStage={onStage} />
      </ViewBar>
      {statuses.length > 1 && (
        <p className="records-intro">
          {counted(statuses.length, 'group')} · {statusCounts(statuses)}
        </p>
      )}
      {cards.some((c) => c.game !== null) && <p className="records-intro">{tr("Where a group's games are between different players, each game has its own table.")}</p>}
      {lastGame !== null && tables.groups.some((g) => !g.finished) && <p className="records-intro">{tr('Still being played: this counts the games finished up to {day}.', { day: formatDay(lastGame) })}</p>}
      <NotHere name={mine.missing} />
      {shown.length === 0 && <Message>{tr('{player} is not in these groups.', { player: search.trim() })}</Message>}
      <div className="season-tables-groups">
        {shownRows(shown, expanded).map((x) =>
          'table' in x ? (
            <GroupStandings key={`${tables.stage} ${tables.groups.indexOf(x.table)}`} g={x.table} title={title(x)} chosen={false} mine={mine.in(x.table)} search={search.trim()} places={tables.places} matches={tables.ranked_by === 'matches'} />
          ) : (
            <GameCardTable key={`${tables.stage} game ${cards.indexOf(x.card)}`} card={x.card} title={title(x)} player={mine.in(x.card)?.name ?? search.trim()} mine={mine.in(x.card)?.row} />
          ),
        )}
      </div>
      <ShowAll total={shown.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
    </>
  );
}

/** StagePick chooses one of a season's stages, and is nothing for a season played in one. */
function StagePick({ tables, word, onStage }: { tables: Tables; word: string; onStage: (stage: string) => void }) {
  if (tables.stages.length <= 1) return null;
  return <SeasonPick id="tables-stage" seasons={tables.stages.map((label) => ({ label }))} value={tables.stage} word={word} inBar onChange={onStage} />;
}

/** Divisions is a league's groups, a fold a division, then those without a table. */
function Divisions({ tables, stageWord, onStage, group, player, me }: { tables: Tables; stageWord: string; onStage: (stage: string) => void; group: string; player: string; me: string | null }) {
  const all = tables.groups;
  const cards = useMemo(() => cardsOf(tables.game_groups), [tables]);
  const mine = useMine(tables, cards, me, group === '' ? player : '');
  return (
    <>
      <Intro>
        <FindMe player={me} onFind={() => me !== null && mine.find(me)} note={mine.note} />
      </Intro>
      <NotHere name={mine.missing} />
      {tables.stages.length > 1 && (
        <ViewBar>
          <StagePick tables={tables} word={stageWord} onStage={onStage} />
        </ViewBar>
      )}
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
      {cards.length > 0 && (
        <details>
          <summary>
            {tr('No table yet')} · {counted(tables.game_groups.length, 'group')}
          </summary>
          <div className="season-tables-groups">
            {cards.map((c, at) => (
              <GameCardTable key={at} card={c} title={cardTitle(c, tables.stage, tables.season)} player={mine.in(c)?.name ?? player} mine={mine.in(c)?.row} />
            ))}
          </div>
        </details>
      )}
    </>
  );
}

const STANDING = { through: 'Through', contending: 'Playing for a place', out: 'Out', final: 'Played in the final', rounds: 'By points over the rounds' } as const;

/** GroupStandings is one group's table, with the way to compare its players; chosen scrolls to it, player is singled out, mine is the reader's own row once they ask for it, and search leaves only the players it finds, uncovered. title names one with no name; places is where a pool's places end, and matches whether points are matches won. */
function GroupStandings({ g, title = g.name, chosen, player = '', mine, search = '', places = null, matches = false }: { g: GroupTable; title?: string; chosen: boolean; player?: string; mine?: Mine; search?: string; places?: number | null; matches?: boolean }) {
  const [expanded, setExpanded] = useState(false);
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
      <GroupHead players={comparable(g)}>
        {title} {!g.finished && <span className={statusClass('good')}>{tr('Running')}</span>}
      </GroupHead>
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
