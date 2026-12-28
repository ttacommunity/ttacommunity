/** A tournament's or group's card and page header. */
import { cardChanged } from '../lib/admin-edits';
import { useState } from 'react';
import * as req from '../lib/admin-requests';
import type { AdminTournament } from '../lib/admin-api';
import SaveBar, { PlacedRefusal, SaveWord } from './SaveBar';
import { useSave } from './useSave';
import AdminCard from './AdminCard';
import FieldGroup from './FieldGroup';
import Markdown from '@ttac/shared/Markdown';

/** CardSettings edits how a tournament or group presents itself on its card and its page's header. */
export default function CardSettings({ t, onReload }: { t: AdminTournament; onReload: () => Promise<void> }) {
  const [card, setCard] = useState(t.card);
  const [shown, setShown] = useState(t.card_shown);
  const saving = useSave();
  const showCard = async (on: boolean) => {
    setShown(on);
    const r = await saving.run(() => req.send(req.setTournament(t.slug, { card_shown: on })), { done: 'Saved', at: 'card shown' });
    if (!r?.ok) setShown(!on);
  };
  const changed = cardChanged(t.card, card);
  const save = async () => {
    const r = await saving.run(() => req.send(req.setCard(t.slug, card)), { done: 'Saved. The cards and the tournament page show it at once.' });
    if (r?.ok) await onReload();
  };
  return (
    <AdminCard id="card-heading" title="Card">
      <p className="muted">
        How it shows on the Hall of Fame and Every Tournament (a group: on its card there, or on the card in the group
        above it), and at the top of its own page. The cards show its short description, not its information box. Leave a box empty to leave it out; with no icon it shows 📜.
      </p>
      <div className="setting">
        <input id="card-shown" type="checkbox" checked={shown} onChange={(e) => void showCard(e.target.checked)} />
        <label htmlFor="card-shown">
          <strong>Card on Every Tournament</strong>
          <span className="muted"> · Saved at once. Every Tournament shows this card when it is ticked and this is in no group; in a group, it is always on the group&apos;s page</span>
        </label>
        <SaveWord save={saving} at="card shown" />
      </div>
      <PlacedRefusal save={saving} at="card shown" />
      <div className="card-fields">
        <label>
          Icon
          <input className="input-antique" id="card-icon" value={card.icon} maxLength={8} placeholder="📜" onChange={(e) => setCard({ ...card, icon: e.target.value })} />
        </label>
        <label className="card-tagline">
          Short description
          <input className="input-antique"
            id="card-tagline"
            value={card.tagline}
            maxLength={60}
            placeholder="e.g. Annual World Championship"
            onChange={(e) => setCard({ ...card, tagline: e.target.value })}
          />
        </label>
        <label className="card-tagline">
          Page subtitle
          <input className="input-antique"
            id="card-subtitle"
            value={card.subtitle}
            maxLength={60}
            placeholder="e.g. 4-Player Competitive Format"
            onChange={(e) => setCard({ ...card, subtitle: e.target.value })}
          />
        </label>
        <label className="card-tagline">
          Cadence
          <input className="input-antique"
            id="card-cadence"
            value={card.cadence}
            maxLength={60}
            placeholder="e.g. Annual (Every Year)"
            onChange={(e) => setCard({ ...card, cadence: e.target.value })}
          />
        </label>
        <label className="card-summary">
          Information box: its About on the Hall of Fame and the text at the top of its page, in markdown
          <textarea className="input-antique"
            id="card-summary"
            value={card.summary}
            maxLength={1000}
            rows={4}
            onChange={(e) => setCard({ ...card, summary: e.target.value })}
          />
        </label>
      </div>
      {card.summary.trim() !== '' && (
        <FieldGroup title="As the site shows it">
          <div className="panel-text">
            <Markdown text={card.summary} />
          </div>
        </FieldGroup>
      )}
      <SaveBar save={saving}>
        <button type="button" className="btn-antique" onClick={() => void save()} disabled={!changed}>
          Save card
        </button>
      </SaveBar>
    </AdminCard>
  );
}
