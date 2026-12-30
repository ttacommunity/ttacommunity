/** The sheet that lists the players of one of CGE's stages, in CGE's order, with where each stands. */
import { useEffect, useRef, useState } from 'react';
import Sheet from '@ttac/shared/Sheet';
import type { Load } from '@ttac/shared/load';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { STATUS_LABELS, type SignUpPlayer } from '../lib/cge-sign-ups';
import AdminTable from './AdminTable';
import { LoadNotice } from './Notice';

interface Props {
  tournament: { cge_tournament: number; name: string };
  stage: number;
  opener: HTMLElement;
  onClose: () => void;
}

export default function CgeSignUpPlayersSheet({ tournament, stage, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [players, setPlayers] = useState<Load<{ players: SignUpPlayer[] }>>({ kind: 'loading' });
  useEffect(() => {
    void req.send<{ players: SignUpPlayer[] }>(req.cgeSignUpPlayers(tournament.cge_tournament, stage)).then((r) => setPlayers(loadOf(r)));
  }, []);
  const zone = viewerZone();
  return (
    <Sheet dialog={dialog} id="cge-sign-up-players" title={`${tournament.name}, stage ${stage}`} opener={opener} onClose={onClose} holds="table">
      <div className="sheet-body">
        {players.kind === 'loading' && <p className="muted">Loading the players…</p>}
        {players.kind === 'error' && <LoadNotice message={players.message} />}
        {players.kind === 'ready' && players.data.players.length === 0 && <p className="muted">CGE lists no player for this stage.</p>}
        {players.kind === 'ready' && players.data.players.length > 0 && (
          <AdminTable caption="The stage's players, in CGE's order">
            <thead>
              <tr>
                <th scope="col">CGE login</th>
                <th scope="col">Our player</th>
                <th scope="col">Stands</th>
                <th scope="col">Since</th>
              </tr>
            </thead>
            <tbody>
              {players.data.players.map((p, i) => (
                <tr key={i}>
                  <th scope="row">{p.login === '' ? 'Deleted account' : p.login}</th>
                  <td>{p.player ?? ''}</td>
                  <td>{STATUS_LABELS[p.status]}</td>
                  <td>{formatInstant(p.changed_at, zone)}</td>
                </tr>
              ))}
            </tbody>
          </AdminTable>
        )}
      </div>
    </Sheet>
  );
}
