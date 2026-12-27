/** Every Tournament's tree: tournaments in the groups admin arranges them in, a card for each group at the top. */
import { tr } from '@ttac/shared/i18n';
import type { CatalogueEntry, CatalogueGroup } from '@ttac/shared/ratings';
import { count } from '@ttac/shared/numbers';
import { activeYears, cardName } from './catalogue-view';

/** The catalogue's tournaments and the groups above them. */
export type Tree = { tournaments: readonly CatalogueEntry[]; groups: readonly CatalogueGroup[] };

/** A card on Every Tournament or a group's page: a group with the shown tournaments under it, or a tournament. */
export type TreeCard = { kind: 'group'; group: CatalogueGroup; tournaments: CatalogueEntry[] } | { kind: 'tournament'; entry: CatalogueEntry };

/** catalogueChildren returns the cards directly under parent ("" for the top level), in the order admin gave them, by name where it gave none. */
export function catalogueChildren(tree: Tree, parent: string): TreeCard[] {
  const groups: TreeCard[] = tree.groups
    .filter((g) => g.parent === parent)
    .map((group) => ({ kind: 'group', group, tournaments: tournamentsUnder(tree, group.slug) }));
  const tournaments: TreeCard[] = tree.tournaments.filter((t) => t.parent === parent).map((entry) => ({ kind: 'tournament', entry }));
  const name = (c: TreeCard) => (c.kind === 'group' ? c.group.name : c.entry.name);
  const place = (c: TreeCard) => (c.kind === 'group' ? c.group.place : c.entry.place);
  return [...groups, ...tournaments].sort((a, b) => place(a) - place(b) || name(a).localeCompare(name(b)));
}

/** everyTournamentCards returns Every Tournament's cards: those at the top level whose card admin has turned on. */
export function everyTournamentCards(tree: Tree): TreeCard[] {
  return catalogueChildren(tree, '').filter((c) => (c.kind === 'group' ? c.group.card_shown : c.entry.card_shown));
}

/** cardTitle is the name a tree card shows. */
export function cardTitle(c: TreeCard): string {
  return c.kind === 'group' ? c.group.name : cardName(c.entry);
}

/** tournamentsUnder returns the tournaments in group slug or any group inside it. */
export function tournamentsUnder(tree: Tree, slug: string): CatalogueEntry[] {
  return tree.tournaments.filter((t) => groupPath(tree, t.parent).some((g) => g.slug === slug));
}

/** groupPath returns the groups from the top level down to slug, slug included; none for a slug in no group. */
export function groupPath(tree: Tree, slug: string): CatalogueGroup[] {
  const path: CatalogueGroup[] = [];
  for (let g = tree.groups.find((x) => x.slug === slug); g !== undefined && path.length < tree.groups.length; g = tree.groups.find((x) => x.slug === g?.parent)) {
    path.unshift(g);
  }
  return path;
}

/** groupRows gives a group card's figures: sums over the shown tournaments under it, and its players counted once. */
export function groupRows(group: CatalogueGroup, tournaments: readonly CatalogueEntry[]): [string, string][] {
  return [
    [tr('Active History'), activeYears(tournaments)],
    [tr('Tournaments'), count(tournaments.length)],
    [tr('Seasons'), count(tournaments.reduce((n, t) => n + t.seasons, 0))],
    [tr('Recorded Database Matches'), count(tournaments.reduce((n, t) => n + t.games, 0))],
    [tr('Players'), count(group.players)],
  ];
}

/** ownOrGroupCard is a tournament's own card, or, when it has none, the card of the nearest group above it that has
 * one (path runs from the top level down); its own empty card when none does. */
export function ownOrGroupCard(own: CatalogueEntry['card'], path: readonly CatalogueGroup[]): CatalogueEntry['card'] {
  const written = (c: CatalogueEntry['card']) => Object.values(c).some((v) => v !== '');
  return written(own) ? own : ([...path].reverse().find((g) => written(g.card))?.card ?? own);
}
