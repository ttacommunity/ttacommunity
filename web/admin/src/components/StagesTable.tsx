/** A season's stages, with their counts and notes, each renamed in place. */
import { Fragment, useState } from 'react';
import type { AdminTournament } from '../lib/admin-api';
import { noteAction, renamedFrom } from '../lib/tournament-page';
import * as req from '../lib/admin-requests';
import NoteBox from './NoteBox';
import AdminTable from './AdminTable';
import RenameForm from './RenameForm';

const NOTE_BUTTON = { close: 'Close', add: 'Add note', edit: 'Edit note' };

type Stages = AdminTournament['seasons'][number]['stages'];

/** StagesTable lists a season's stages with their players, games and notes; a row's buttons open its note to edit
 * or its name to change among the names of every stage of the season (all). */
export default function StagesTable({ slug, season, rows, all, onReload }: { slug: string; season: string; rows: Stages; all: Stages; onReload: () => Promise<void> }) {
  const [editing, setEditing] = useState('');
  const [renaming, setRenaming] = useState<string | null>(null);
  return (
    <AdminTable caption={`Season ${season}'s stages`}>
      <thead>
        <tr>
          <th scope="col">Stage</th>
          <th scope="col">Players</th>
          <th scope="col">Games</th>
          <th scope="col">Note</th>
          <th scope="col">
            <span className="visually-hidden">Actions</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((st) => (
          <Fragment key={st.label}>
            <tr>
              <th scope="row">
                {st.label}
                {renamedFrom(st.label, st.original_name) !== null && (
                  <span className="row-detail muted">imported as {renamedFrom(st.label, st.original_name)}</span>
                )}
              </th>
              <td>{st.players}</td>
              <td>{st.finished}</td>
              <td className="stage-note">{st.note}</td>
              <td>
                <button
                  type="button"
                  className="btn-antique btn-compact"
                  aria-expanded={editing === st.label}
                  onClick={() => setEditing(editing === st.label ? '' : st.label)}
                >
                  {NOTE_BUTTON[noteAction(editing === st.label, st.note)]}
                </button>{' '}
                <button type="button" className="btn-antique btn-compact" aria-expanded={renaming === st.label} onClick={() => setRenaming(renaming === st.label ? null : st.label)}>
                  Rename
                </button>
              </td>
            </tr>
            {renaming === st.label && (
              <tr>
                <td colSpan={5}>
                  <RenameForm
                    kind="stage"
                    current={st.label}
                    taken={all.map((o) => o.label)}
                    rename={(name) => req.renameStage(slug, season, st.label, name)}
                    onDone={() => {
                      setRenaming(null);
                      void onReload();
                    }}
                  />
                </td>
              </tr>
            )}
            {editing === st.label && (
              <tr>
                <td colSpan={5}>
                  <NoteBox slug={slug} season={season} stage={st.label} initial={st.note} onSaved={() => void onReload()} />
                </td>
              </tr>
            )}
          </Fragment>
        ))}
      </tbody>
    </AdminTable>
  );
}
