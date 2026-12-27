/** Admin's card order: the lists to choose from, a list's cards as an order list shows them, and their order after a move. */
import type { components } from '@ttac/shared/api';
import { moved } from '@ttac/shared/move';
import type { OrderItem } from '@ttac/shared/OrderList';

type CardList = components['schemas']['CardList'];

/** listChoices are the lists to choose from: the front page, then each group's page, as the API sends them. */
export function listChoices(lists: readonly CardList[]): { value: string; label: string }[] {
  return lists.map((l) => ({ value: l.group, label: l.group === '' ? 'All tournaments (the front page)' : l.name }));
}

/** cardItems are the cards of group's list, a group tagged as one; none when there is no such list. */
export function cardItems(lists: readonly CardList[], group: string): OrderItem[] {
  const list = lists.find((l) => l.group === group);
  return (list?.cards ?? []).map((c) => ({ key: c.slug, name: c.name, tag: c.is_group ? 'Group' : undefined }));
}

/** orderedSlugs are the cards' slugs after the card at from moves to index to. */
export function orderedSlugs(items: readonly OrderItem[], from: number, to: number): string[] {
  return moved(items, from, to).map((c) => c.key);
}
