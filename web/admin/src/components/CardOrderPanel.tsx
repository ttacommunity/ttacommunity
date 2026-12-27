/** The order of the tournament cards, on All tournaments or a group's page: a list chosen at the top, its cards moved a place at a time, each move saved. */
import { useEffect, useState } from 'react';
import type { components } from '@ttac/shared/api';
import OrderList from '@ttac/shared/OrderList';
import * as req from '../lib/admin-requests';
import { cardItems, listChoices, orderedSlugs } from '../lib/card-order';
import { loadFailure, outcomeOf, type Outcome } from '../lib/outcome';
import AdminCard from './AdminCard';
import Notice from './Notice';

type CardList = components['schemas']['CardList'];

/** CardOrderPanel shows the chosen list's cards in the site's order and saves each move. */
export default function CardOrderPanel() {
  const [lists, setLists] = useState<CardList[] | null>(null);
  const [group, setGroup] = useState('');
  const [outcome, setOutcome] = useState<Outcome | null>(null);

  const load = async () => {
    const r = await req.send<CardList[]>(req.cardOrder);
    if (r.ok) setLists(r.data);
    else setOutcome(loadFailure(r.message, 'cards'));
  };
  useEffect(() => {
    void load();
  }, []);

  const items = lists === null ? [] : cardItems(lists, group);
  const move = async (from: number, to: number) => {
    const slugs = orderedSlugs(items, from, to);
    const r = await req.send(req.setCardOrder(group, slugs));
    setOutcome(outcomeOf(r, `Moved ${items[from].name}. The site shows the new order within five minutes.`, 'cards'));
    await load();
  };

  return (
    <AdminCard id="cards-heading" title="Card order">
      <p className="muted">
        The order of the cards on All tournaments and on each group&apos;s page. A new tournament or group, or one moved into
        another group, goes to the bottom of its list.
      </p>
      {lists !== null && (
        <div className="admin-add">
          <label className="card-order-pick">
            List
            <select className="input-antique" value={group} onChange={(e) => setGroup(e.target.value)}>
              {listChoices(lists).map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </select>
          </label>
        </div>
      )}
      <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      {lists !== null && items.length === 0 && <p className="muted">This list shows no cards.</p>}
      <OrderList items={items} label="Cards in the site's order" counts="places" onMove={(from, to) => void move(from, to)} />
    </AdminCard>
  );
}
