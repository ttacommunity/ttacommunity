/** What the seeding tool made: the names to check, the players in seeding order and their groups, to copy or download. */
import { Fragment, useState } from 'react';
import Note from '@ttac/shared/Note';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { statusClass } from '@ttac/shared/status';
import SubTabs from '@ttac/shared/SubTabs';
import { ColumnNote } from '@ttac/shared/Tip';
import { groupsBlocker, groupsOf, groupText, playerNotes, playerTags, ratingsName, SEED_COLUMNS, timeoutsNote, timeoutText, toCheck, type Seeding, type SeededPlayer } from '../lib/seeding';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import CopyButton from './CopyButton';

interface Props {
  seeding: Seeding;
  /** The groups it was asked for. */
  asked: { groups: number; group_size: number; ordering: string; tournament?: string; cge_tournament?: number };
  /** Whether the players or settings have changed since. */
  stale: boolean;
  onDownload: () => void;
}

/** SeedingResult shows a seeding, with its groups in a tab of their own. */
export default function SeedingResult({ seeding, asked, stale, onDownload }: Props) {
  const [tab, setTab] = useState('seeding');
  const { players, ratings_month: month } = seeding;
  const signUps = asked.cge_tournament !== undefined;
  const tabs = [
    { value: 'seeding', label: 'Seeding', panel: <SeedsTable players={players} tournament={asked.tournament !== undefined} signUps={signUps} /> },
    { value: 'groups', label: 'Groups', panel: <GroupsTable players={players} size={asked.group_size} blocker={groupsBlocker(asked, players.length)} /> },
  ];
  return (
    <>
      <AdminCard id="seeded-heading" title={`${players.length} seeded`}>
        {stale && <Note>The players or settings have changed since. Press Seed to use them.</Note>}
        {asked.ordering === 'ratings' && <p className="muted">{month === null ? 'There are no official ratings, so the order is random.' : `By the ${ratingsName(month)}.`}</p>}
        {toCheck(seeding, signUps).map((c) => (
          <p key={c.label}>
            {c.label} ({c.names.length}): {c.names.join(', ')}
          </p>
        ))}
        <div className="run-block">
          <button type="button" className="btn-antique" onClick={onDownload}>
            Download CSV
          </button>
        </div>
      </AdminCard>
      <SubTabs name="Seeding and groups" label="Show" tabs={tabs} chosen={tab} onChoose={setTab} />
    </>
  );
}

/** SeedsTable lists the players in seeding order, or by the column chosen, with their rank, group and timeouts, those in the tournament chosen in a column of their own; signUps says they joined a stage on CGE. */
function SeedsTable({ players, tournament, signUps }: { players: readonly SeededPlayer[]; tournament: boolean; signUps: boolean }) {
  const [rows, sort, sortBy] = useSort(
    players.map((p, i) => ({ ...p, seed: i + 1 })),
    SEED_COLUMNS,
  );
  return (
    <AdminCard label="Seeding">
      <AdminTable caption="Seeding">
        <thead>
          <tr>
            <SortHeader col="seed" sort={sort} onSort={sortBy}>
              Seed
            </SortHeader>
            <SortHeader col="player" sort={sort} onSort={sortBy}>
              Player
            </SortHeader>
            <SortHeader col="rank" sort={sort} onSort={sortBy}>
              Rank
            </SortHeader>
            <SortHeader col="group" sort={sort} onSort={sortBy}>
              Group
            </SortHeader>
            <SortHeader col="timeouts" sort={sort} onSort={sortBy}>
              Timeouts, 12 months
            </SortHeader>
            {tournament && (
              <SortHeader col="tournament" sort={sort} onSort={sortBy} hint="Out of their games in every season of the tournament chosen">
                Timeouts, tournament
              </SortHeader>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((p) => (
            <tr key={p.seed}>
              <td>{p.seed}</td>
              <th scope="row">
                {p.name}
                {playerTags(p).map((t) => (
                  <Fragment key={t.label}>
                    {' '}
                    <span className={statusClass(t.tone)}>{t.label}</span>
                  </Fragment>
                ))}
                <ColumnNote note={timeoutsNote(p.timeouts)} label={`Where ${p.name} timed out`} />
                {playerNotes(p, signUps).map((n) => (
                  <span key={n} className="row-detail muted">
                    {n}
                  </span>
                ))}
              </th>
              <td>{p.rank ?? '–'}</td>
              <td>{p.group ?? '–'}</td>
              <td>{timeoutText(p.timed_out, p.games)}</td>
              {tournament && <td>{timeoutText(p.tournament_timed_out, p.tournament_games)}</td>}
            </tr>
          ))}
        </tbody>
      </AdminTable>
    </AdminCard>
  );
}

/** GroupsTable lists the groups, each player with their seed, or says why there are none. */
function GroupsTable({ players, size, blocker }: { players: readonly SeededPlayer[]; size: number; blocker: string }) {
  if (blocker !== '') {
    return (
      <AdminCard label="Groups">
        <p className="muted">{blocker}</p>
      </AdminCard>
    );
  }
  const groups = groupsOf(players);
  return (
    <AdminCard label="Groups">
      <p className="muted">Each player’s seed is beside their name.</p>
      <div className="run-block">
        <CopyButton label={groups.length === 1 ? 'Copy group' : 'Copy all groups'} text={groups.map(groupText).join('\n')} />
      </div>
      <AdminTable caption="Groups">
        <thead>
          <tr>
            <th scope="col">Group</th>
            {Array.from({ length: size }, (_, i) => i + 1).map((n) => (
              <th key={n} scope="col">
                Player {n}
              </th>
            ))}
            <th scope="col">
              <span className="visually-hidden">Actions</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {groups.map((g, i) => (
            <tr key={i}>
              <th scope="row">{i + 1}</th>
              {g.map((p) => (
                <td key={p.seed}>
                  {p.name} <span className="muted">{p.seed}</span>
                </td>
              ))}
              <td>
                <CopyButton label="Copy" row={`group ${i + 1}`} text={groupText(g)} />
              </td>
            </tr>
          ))}
        </tbody>
      </AdminTable>
    </AdminCard>
  );
}
