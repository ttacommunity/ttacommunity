/** Admin's barred TTA Pulse players: reviewing CGE launch refusal blocks and unblocking them. */
import { useCallback, useEffect, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import { formatTime, viewerZone } from '@ttac/shared/time';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { formatPulseBlockReason, formatPulseBlockScope, type AdminPulseBlock } from '../lib/pulse-admin';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

/** PulseBlocksCard lists members barred after CGE launch refusals and unblocks one on demand. */
export default function PulseBlocksCard() {
  const zone = viewerZone();
  const [blocks, setBlocks] = useState<Load<AdminPulseBlock[]>>({ kind: 'loading' });
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const reload = useCallback(async () => {
    const res = loadOf(await req.send<{ blocks: AdminPulseBlock[] }>(req.pulseBlocks));
    setBlocks(res.kind === 'ready' ? { kind: 'ready', data: res.data.blocks } : res);
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);

  const handleUnblock = async (b: AdminPulseBlock) => {
    setBusy(true);
    setNotice(null);
    const res = await req.send(req.clearPulseBlock(b.member_id));
    setBusy(false);
    if (!res.ok) {
      setNotice(res.message);
      return;
    }
    setNotice(`Unblocked ${b.player}.`);
    await reload();
  };

  return (
    <AdminCard id="pulse-cge-blocks" title="Blocked Players">
      <p className="muted">
        Players automatically barred from TTA Pulse after CGE refused to launch their game. Unblock a player once they
        own the required expansion or reconnect their CGE account.
      </p>

      {notice && (
        <p role="status" className="muted">
          {notice}
        </p>
      )}
      <Loading load={blocks} />
      {blocks.kind === 'ready' && blocks.data.length === 0 && (
        <p className="muted">No players are currently barred from TTA Pulse.</p>
      )}
      {blocks.kind === 'ready' && blocks.data.length > 0 && (
        <AdminTable caption="Players barred from TTA Pulse">
          <thead>
            <tr>
              <th>Player</th>
              <th>Reason</th>
              <th>Scope</th>
              <th>Blocked</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            {blocks.data.map((b) => (
              <tr key={b.member_id}>
                <th scope="row">{b.player}</th>
                <td>{formatPulseBlockReason(b.reason)}</td>
                <td>{formatPulseBlockScope(b.card_set)}</td>
                <td>{formatTime(b.blocked_at, zone)}</td>
                <td>
                  <button
                    type="button"
                    className="btn-antique btn-compact"
                    disabled={busy}
                    onClick={() => void handleUnblock(b)}
                  >
                    Unblock
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </AdminTable>
      )}
    </AdminCard>
  );
}
