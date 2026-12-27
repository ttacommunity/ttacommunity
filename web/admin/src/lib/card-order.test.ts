import { describe, expect, it } from 'vitest';
import type { components } from '@ttac/shared/api';
import { cardItems, listChoices, orderedSlugs } from './card-order';

type CardList = components['schemas']['CardList'];

const lists: CardList[] = [
  { group: '', name: '', cards: [{ slug: 'open', name: 'Invented Open', is_group: false }, { slug: 'cups', name: 'Cups', is_group: true }] },
  { group: 'cups', name: 'Cups', cards: [{ slug: 'cup', name: 'Invented Cup', is_group: false }] },
];

describe('card order', () => {
  it('offers the front page, then each group', () => {
    expect(listChoices(lists)).toEqual([
      { value: '', label: 'All tournaments (the front page)' },
      { value: 'cups', label: 'Cups' },
    ]);
  });

  it('tags a group among the cards', () => {
    expect(cardItems(lists, '').map((c) => c.tag)).toEqual([undefined, 'Group']);
  });

  it.each([
    ['the front page', '', ['open', 'cups']],
    ['a group', 'cups', ['cup']],
    ['a list no longer there', 'gone', []],
  ])('lists the cards of %s', (_, group, want) => {
    expect(cardItems(lists, group).map((c) => c.key)).toEqual(want);
  });

  it('sends the cards in their new order', () => {
    expect(orderedSlugs(cardItems(lists, ''), 1, 0)).toEqual(['cups', 'open']);
  });
});
