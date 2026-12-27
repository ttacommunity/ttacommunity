import { describe, expect, it } from 'vitest';
import type { CatalogueEntry, CatalogueGroup } from '@ttac/shared/ratings';
import { catalogueChildren, everyTournamentCards, groupPath, groupRows, ownOrGroupCard, type Tree, type TreeCard } from './catalogue-tree';

const card = { icon: '', tagline: '', summary: '', subtitle: '', cadence: '' };

function entry(slug: string, parent: string, more: Partial<CatalogueEntry> = {}): CatalogueEntry {
  return { slug, name: slug, parent, card_shown: true, place: 1, seasons: 1, games: 1, players: 1, first_game: null, last_game: null, rankings: [], bracket: false, card, ...more };
}

function group(slug: string, parent: string, more: Partial<CatalogueGroup> = {}): CatalogueGroup {
  return { slug, name: slug, parent, card_shown: true, place: 1, card, players: 1, ...more };
}

// circuit > inner > a; circuit > b; lone in no group.
const tree: Tree = {
  tournaments: [entry('a', 'inner'), entry('b', 'circuit'), entry('lone', '')],
  groups: [group('circuit', ''), group('inner', 'circuit')],
};

function names(cards: TreeCard[]): string[] {
  return cards.map((c) => (c.kind === 'group' ? `${c.group.slug}[${c.tournaments.map((t) => t.slug).join(',')}]` : c.entry.slug));
}

describe('catalogueChildren', () => {
  it.each([
    ['the top level: a group with every tournament under it, and a tournament in none', '', ['circuit[a,b]', 'lone']],
    ['a group: its groups and its own tournaments', 'circuit', ['b', 'inner[a]']],
    ['a group holding only a tournament', 'inner', ['a']],
    ['a tournament, which holds nothing', 'a', []],
  ])('%s', (_case, parent, want) => {
    expect(names(catalogueChildren(tree, parent))).toEqual(want);
  });

  it.each([
    ['by place, groups and tournaments together', [3, 1, 2], ['b', 'inner[]', 'a']],
    ['by name where places tie', [1, 1, 1], ['a', 'b', 'inner[]']],
  ])('orders the cards %s', (_case, [a, b, inner], want) => {
    const t: Tree = { tournaments: [entry('a', 'top', { place: a }), entry('b', 'top', { place: b })], groups: [group('top', ''), group('inner', 'top', { place: inner })] };
    expect(names(catalogueChildren(t, 'top'))).toEqual(want);
  });
});

describe('groupPath', () => {
  it.each([
    ['a nested group', 'inner', ['circuit', 'inner']],
    ['a top-level group', 'circuit', ['circuit']],
    ['no group', '', []],
    ['an unknown slug', 'nowhere', []],
  ])('%s', (_case, slug, want) => {
    expect(groupPath(tree, slug).map((g) => g.slug)).toEqual(want);
  });

  it('stops when two groups name each other as parent', () => {
    expect(groupPath({ tournaments: [], groups: [group('x', 'y'), group('y', 'x')] }, 'x').map((g) => g.slug)).toEqual(['y', 'x']);
  });
});

describe('groupRows', () => {
  it('sums the tournaments under a group, counts them, and gives its players counted once', () => {
    const rows = groupRows({ ...group('g', ''), players: 4100 }, [
      entry('a', 'g', { seasons: 3, games: 1200, first_game: '2019-05-01', last_game: '2022-01-01' }),
      entry('b', 'g', { seasons: 2, games: 34, first_game: '2021-01-01', last_game: '2026-03-01' }),
    ]);
    expect(rows).toEqual([
      ['Active History', '2019 – 2026'],
      ['Tournaments', '2'],
      ['Seasons', '5'],
      ['Recorded Database Matches', '1,234'],
      ['Players', '4,100'],
    ]);
  });
});

describe('ownOrGroupCard', () => {
  const written = (tagline: string) => ({ ...card, tagline });
  const top = { ...group('circuit', ''), card: written('Circuit') };
  const inner = { ...group('inner', 'circuit'), card: written('Inner') };
  const blank = group('blank', 'circuit');
  it.each([
    ['its own card, when written', written('Own'), [top, inner], 'Own'],
    ['the nearest group with a card', card, [top, inner], 'Inner'],
    ['past a group with none', card, [top, blank], 'Circuit'],
    ['none, in no group', card, [], ''],
  ])('%s', (_case, own, path, want) => {
    expect(ownOrGroupCard(own, path).tagline).toBe(want);
  });
});

describe('everyTournamentCards', () => {
  const off = <T extends { card_shown: boolean }>(x: T): T => ({ ...x, card_shown: false });
  it.each([
    ['every top-level card turned on', tree, ['circuit[a,b]', 'lone']],
    ['not a tournament whose card is off', { ...tree, tournaments: [entry('a', 'inner'), entry('b', 'circuit'), off(entry('lone', ''))] }, ['circuit[a,b]']],
    ['not a group whose card is off, nor anything in it', { ...tree, groups: [off(group('circuit', '')), group('inner', 'circuit')] }, ['lone']],
  ])('%s', (_case, t, want) => {
    expect(names(everyTournamentCards(t))).toEqual(want);
  });

  it('leaves a group page listing everything in it, cards off or on', () => {
    const t = { tournaments: [off(entry('a', 'inner')), off(entry('b', 'circuit')), entry('lone', '')], groups: [group('circuit', ''), off(group('inner', 'circuit'))] };
    expect(names(catalogueChildren(t, 'circuit'))).toEqual(['b', 'inner[a]']);
  });
});
