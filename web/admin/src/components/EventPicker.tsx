/** EventPicker is the site events a notification endpoint takes: each chosen one a chip that removes it, then a list of the rest, by group, with Add. */
import Chip from '@ttac/shared/Chip';
import { useState } from 'react';
import type { components } from '@ttac/shared/api';
import { EVENTS, eventChoices, toggled } from '../lib/notification-endpoints';
import './EventPicker.css';

type Event = components['schemas']['NotificationEvent'];

/** EventPicker shows events and calls onChange with them changed, in EVENTS's order. */
export default function EventPicker({ events, onChange }: { events: Event[]; onChange: (events: Event[]) => void }) {
  const [adding, setAdding] = useState('');
  const groups = eventChoices(events);
  const add = () => {
    const chosen = EVENTS.find((e) => e.key === adding);
    if (chosen === undefined) return;
    onChange(toggled(events, chosen.key, true));
    setAdding('');
  };
  return (
    <div className="event-picker">
      {events.length === 0 ? (
        <p className="muted">None yet.</p>
      ) : (
        <div className="event-chips">
          {EVENTS.filter((e) => events.includes(e.key)).map((e) => (
            <Chip key={e.key} removeLabel={`Remove ${e.label}`} onRemove={() => onChange(toggled(events, e.key, false))}>
              {e.label}
            </Chip>
          ))}
        </div>
      )}
      {groups.length > 0 && (
        <div className="event-add">
          <select className="input-antique" aria-label="An event to add" value={adding} onChange={(e) => setAdding(e.target.value)}>
            <option value="">Choose an event…</option>
            {groups.map((g) => (
              <optgroup key={g.group} label={g.group}>
                {g.events.map((e) => (
                  <option key={e.key} value={e.key}>
                    {e.label}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
          <button type="button" className="btn-antique" disabled={adding === ''} onClick={add}>
            Add event
          </button>
        </div>
      )}
      <p className="muted">Player feedback and Pulse pact reports name players: send them only to a private staff channel.</p>
    </div>
  );
}
