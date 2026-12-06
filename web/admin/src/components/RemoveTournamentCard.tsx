/** Removing a tournament with no seasons, or a group holding nothing, after asking. */
import { useDialog } from '@ttac/shared/Dialog';
import * as req from '../lib/admin-requests';
import AdminCard from './AdminCard';
import SaveBar from './SaveBar';
import { useSave } from './useSave';

/** RemoveTournamentCard removes the tournament or group slug, named name, once confirmed, then goes to the list. */
export default function RemoveTournamentCard({ slug, name, group }: { slug: string; name: string; group: boolean }) {
  const dialog = useDialog();
  const saving = useSave();
  const what = group ? 'group' : 'tournament';
  const remove = async (opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: `Remove ${name}?`, text: `Its settings, card and place in the rankings go with it.`, action: `Remove ${what}`, final: true },
      opener,
    );
    if (!sure) return;
    const r = await saving.run(() => req.send(req.removeTournament(slug)), { done: 'Removed', working: 'Removing…' });
    if (r?.ok) window.location.href = '/';
  };
  return (
    <AdminCard id="remove-heading" title={`Remove this ${what}`}>
      {dialog.element}
      <p className="muted">
        {group ? 'It holds nothing.' : 'It has no seasons.'} A {what} a CGE tournament is still linked to stays: move the seasons holding that CGE
        tournament&apos;s games first.
      </p>
      <SaveBar save={saving}>
        <button type="button" className="btn-danger" onClick={(e) => void remove(e.currentTarget)}>
          Remove {what}
        </button>
      </SaveBar>
    </AdminCard>
  );
}
