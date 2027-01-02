/** The team tables of a season played by named teams: a league's a fold a division, the top one open; otherwise a stage at a time. A search finds a team or a player and singles the team out. Teams are covered until the reader reveals them. */
import { useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import type { SeasonTables, TeamRow, TeamTable } from '@ttac/shared/ratings';
import { statusClass } from '@ttac/shared/status';
import { ColumnNote } from '@ttac/shared/Tip';
import { tableTitle, teamDivisions, teamFound, teamPlayers, teamTablesOf } from '../lib/season-tables';
import { shownRows } from '../lib/show-all';
import Message from './Message';
import PlaceMark from './PlaceMark';
import PlayerLink from './PlayerLink';
import PlayerSearch from './PlayerSearch';
import ScrollTable from './ScrollTable';
import SeasonPick from './SeasonPick';
import ShowAll from './ShowAll';
import { RevealButton, SpoilerButton } from './Spoilers';
import { useRevealed } from './useSpoilers';
import ViewBar from './ViewBar';
import './TeamTables.css';

interface Props {
  tables: SeasonTables;
  /** The tournament's word for a stage. */
  stageWord: string;
  onStage: (stage: string) => void;
  /** The player the address singles out, '' for none. */
  asked: string;
  /** The reader's player, from useMyPlayer. */
  me: string | null;
}

/** TeamTables shows a season's team tables, with the bar that chooses a stage and searches them. */
export default function TeamTables({ tables, stageWord, onStage, asked, me }: Props) {
  const [search, setSearch] = useState(asked);
  const found = teamTablesOf(tables.teams, search);
  const title = (t: TeamTable) => tableTitle(t.name, tables.stage, tables.season);
  return (
    <div className="season-tables">
      <div className="season-tables-intro">
        <p className="records-intro">
          {tr("A team's points are its players' points together.")}
          {tables.teams.some((t) => t.teams.some((team) => team.players.some((p) => !p.counted))) && <> {tr('Points in brackets did not count: only the best players of a team do here.')}</>}
        </p>
        <SpoilerButton />
      </div>
      <ViewBar actions={<PlayerSearch players={teamPlayers(tables.teams).map((name) => ({ name }))} value={search} onChange={setSearch} me={{ player: me, does: 'find' }} />}>
        {tables.stages.length > 1 && <SeasonPick id="tables-stage" seasons={tables.stages.map((label) => ({ label }))} value={tables.stage} word={stageWord} inBar onChange={onStage} />}
      </ViewBar>
      {found.length === 0 && <Message>{tr('{player} is not in these groups.', { player: search.trim() })}</Message>}
      {teamDivisions(found).map(({ division, tables: of }) =>
        division === '' ? (
          <Tables key={tables.stage} tables={of} title={title} search={search} />
        ) : (
          <details key={`${division} ${search.trim() !== ''}`} open={search.trim() !== '' || of.some((t) => t.top_division)}>
            <summary>
              {division} · {counted(of.length, 'group')}
            </summary>
            <Tables tables={of} title={title} search={search} />
          </details>
        ),
      )}
    </div>
  );
}

/** Tables is tables side by side, a long list cut to its first until expanded. */
function Tables({ tables, title, search }: { tables: TeamTable[]; title: (t: TeamTable) => string; search: string }) {
  const [expanded, setExpanded] = useState(false);
  return (
    <>
      <div className="season-tables-groups">
        {shownRows(tables, expanded).map((t) => (
          <TeamStandings key={t.name} t={t} title={title(t)} search={search} />
        ))}
      </div>
      <ShowAll total={tables.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
    </>
  );
}

/** TeamStandings is one table of teams. */
function TeamStandings({ t, title, search }: { t: TeamTable; title: string; search: string }) {
  const rows = useRevealed<string>();
  return (
    <section className="season-tables-group">
      <div className="season-tables-head">
        <h4>
          {title} {!t.finished && <span className={statusClass('good')}>{tr('Running')}</span>}
        </h4>
      </div>
      <ScrollTable label={title}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('Final table of {group}', { group: title })}</caption>
          <thead>
            <tr>
              <th scope="col">#</th>
              <th scope="col">{tr('Team')}</th>
              <th scope="col" className="col-num">
                <span className="label-full">{tr('Points')}</span>
                <span className="label-short">{tr('Pts')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {t.teams.map((team) => (
              <TeamLine key={team.name} team={team} chosen={teamFound(team, search)} shown={rows.isShown(team.name)} onReveal={() => rows.toggle(team.name)} />
            ))}
          </tbody>
        </table>
      </ScrollTable>
    </section>
  );
}

/** TeamLine is a team's line, its players under its name. Covered, it gives only the place, until revealed; one the search finds never is. */
function TeamLine({ team, chosen, shown, onReveal }: { team: TeamRow; chosen: boolean; shown: boolean; onReveal: () => void }) {
  if (!shown && !chosen) {
    return (
      <tr className="season-tables-covered">
        <td>
          <PlaceMark place={team.place} medal={team.medal} />
        </td>
        <td colSpan={2}>
          <RevealButton shown={false} what="team" onToggle={onReveal} />
        </td>
      </tr>
    );
  }
  return (
    <tr className={chosen ? 'row-chosen' : undefined}>
      <td>
        <PlaceMark place={team.place} medal={team.medal} />
      </td>
      <td>
        <strong>{team.name}</strong>
        <ColumnNote note={team.ruling ?? undefined} label={tr('Why this place')} />
        <ul className="team-players">
          {team.players.map((p, i) => (
            <li key={i}>
              <PlayerLink name={p.name} /> {p.counted ? points(p.points) : `(${points(p.points)})`}
            </li>
          ))}
        </ul>
      </td>
      <td className="cell-num">{points(team.points)}</td>
    </tr>
  );
}

/** points gives points to two decimals at most: level players share them, such as 2.33. */
const points = (n: number) => String(Math.round(n * 100) / 100);
