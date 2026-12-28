/** The tournaments FAQ as its pages show it: its home (the rules every tournament shares, then the active and archived tournaments), each tournament's full rules, and what a tournament's own page shows of them. */
import type { components } from '@ttac/shared/api';
import { tr } from '@ttac/shared/i18n';
import type { Tree } from './catalogue-tree';
import { catalogueHref, regulationsBox, type RegulationsBox } from './catalogue-view';

export type TournamentFaq = components['schemas']['TournamentFaq'];

const FAQ = '/tournaments/faq/';

/** faqTournamentHref is the address of a tournament's full rules in the FAQ. */
export function faqTournamentHref(slug: string): string {
  return `${FAQ}?t=${encodeURIComponent(slug)}`;
}

/** archived says whether a tournament's last game is over two years before today (both YYYY-MM-DD); one with no game yet is not. */
export function archived(lastGame: string | undefined, today: string): boolean {
  if (lastGame === undefined) return false;
  return lastGame < `${Number(today.slice(0, 4)) - 2}${today.slice(4)}`;
}

/** A tournament in the FAQ's lists: its name and the address of its rules. */
export interface FaqLink {
  name: string;
  href: string;
}

export interface FaqHome {
  sections: { id: string; title: string; markdown: string }[];
  active: { title: string; tournaments: FaqLink[] }[];
  archived: FaqLink[];
}

/** faqHome gives the FAQ's own sections, its active tournaments by group in the order sent (those in none under Tournaments), and its archived ones. */
export function faqHome(faq: TournamentFaq, today: string): FaqHome {
  const active = new Map<string, FaqLink[]>();
  const old: FaqLink[] = [];
  for (const t of faq.tournaments) {
    const link = { name: t.name, href: faqTournamentHref(t.slug) };
    if (archived(t.last_game, today)) {
      old.push(link);
      continue;
    }
    const title = t.group === '' ? tr('Tournaments') : t.group;
    active.set(title, [...(active.get(title) ?? []), link]);
  }
  return {
    sections: faq.sections.map((s) => ({ id: s.slug, title: s.title, markdown: s.body })),
    active: [...active].map(([title, tournaments]) => ({ title, tournaments })),
    archived: old,
  };
}

export interface FaqTournamentView {
  name: string;
  /** group is the group it sits in, "" for none or when the group has its own name. */
  group: string;
  archived: boolean;
  box: RegulationsBox | null;
  /** href is its own page, with its seasons and results. */
  href: string;
}

/** faqTournament gives a tournament's full rules: admin's, else CGE's newest description; null for one the FAQ does not hold. */
export function faqTournament(faq: TournamentFaq, slug: string, today: string): FaqTournamentView | null {
  const t = faq.tournaments.find((x) => x.slug === slug);
  if (t === undefined) return null;
  return {
    name: t.name,
    group: t.group === t.name ? '' : t.group,
    archived: archived(t.last_game, today),
    box: regulationsBox({ rules: t.cge_rules === undefined ? [] : [t.cge_rules], regulations: t.regulations }),
    href: catalogueHref(t.slug),
  };
}

/** inFaq says whether the FAQ holds a tournament: the top group it sits in, or itself at the top, is shown in the cards. */
export function inFaq(tree: Tree, slug: string): boolean {
  const t = tree.tournaments.find((e) => e.slug === slug);
  if (t === undefined) return false;
  let top: { parent: string; card_shown: boolean } = t;
  const seen = new Set<string>();
  while (top.parent !== '' && !seen.has(top.parent)) {
    seen.add(top.parent);
    const up = tree.groups.find((g) => g.slug === top.parent);
    if (up === undefined) return false;
    top = up;
  }
  return top.parent === '' && top.card_shown;
}

/** What a tournament's own page shows of its rules: its format in brief with a link to the FAQ's, or, outside the FAQ, the full box. */
export type RulesOnPage = { box: RegulationsBox; faq: string | null } | null;

/** rulesOnPage gives a tournament its full rules box, the one its FAQ page shows, with the link to that page when the FAQ holds it; null for no rules. */
export function rulesOnPage(
  t: { slug: string; rules: readonly { name: string; description: string; url: string }[]; regulations?: string | null },
  held: boolean,
): RulesOnPage {
  const box = regulationsBox(t);
  return box === null ? null : { box, faq: held ? faqTournamentHref(t.slug) : null };
}
