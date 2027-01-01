/** The site's sections and their pages, the one list the header, its phone menu and the breadcrumb are built from. */

/** NavCount is what a signed-in player has not seen yet, counted beside a section or page: new videos, or news. */
export type NavCount = 'movies' | 'news';

/** countLabels name each count for a screen reader. */
export const countLabels: Record<NavCount, string> = { movies: 'New videos', news: 'Unread news' };

export interface NavPage {
  label: string;
  href: string;
  /** One line under the label in the section's menu. */
  description: string;
  count?: NavCount;
  /** The key of the feature it belongs to, when admin can hide it: only whoever sees the feature sees the page. */
  feature?: string;
}

/** A section opens a menu of its pages; one without pages, Home, is a plain link. */
export interface NavSection {
  label: string;
  href?: string;
  pages: NavPage[];
  count?: NavCount;
  /** As a page's, for a whole section. */
  feature?: string;
}

/** sections is every section in the header's order. A page is added when it exists. */
export const sections: readonly NavSection[] = [
  { label: 'Home', href: '/', pages: [] },
  {
    label: 'Ratings',
    pages: [
      { label: 'Leaderboard', href: '/ratings/', description: 'Every rated player, by format' },
      { label: 'Compare players', href: '/ratings/compare/', description: 'Results, head to head, ratings and win chance, side by side' },
      { label: 'Model analysis', href: '/ratings/analysis/', description: 'How well the ratings predict results' },
      { label: 'Methodology', href: '/ratings/methodology/', description: 'How the ratings are worked out' },
      { label: 'FAQ & guide', href: '/ratings/faq/', description: 'The questions players ask' },
    ],
  },
  {
    label: 'Tournaments',
    pages: [
      { label: 'All tournaments', href: '/tournaments/', description: 'Every tournament on record' },
      { label: 'Current tournaments', href: '/tournaments/current/', description: 'Taking players now, and under way', feature: 'current-tournaments' },
      { label: 'Brackets', href: '/tournaments/brackets/', description: 'Grand Slams round by round, to the final' },
      { label: 'Hall of Fame', href: '/tournaments/hall-of-fame/', description: 'Champions and podiums, series by series' },
      { label: 'Player results', href: '/tournaments/results/', description: 'How a player did in every tournament they played in' },
      { label: 'Community leaderboard', href: '/tournaments/community/', description: 'Standings under the Best-8 system' },
      { label: 'Blitz', href: '/blitz/', description: 'Weekly pairings, results and standings' },
      { label: 'FAQ & rules', href: '/tournaments/faq/', description: 'How each tournament runs, and the rules they share' },
    ],
  },
  {
    label: 'Leaders & Wonders',
    feature: 'game-cards',
    pages: [
      { label: 'Card Statistics', href: '/ratings/cards/', description: 'Appearances, format-adjusted deltas, and Glicko-D strength by card' },
      { label: 'Card Combos', href: '/ratings/cards/combos/', description: 'Combine multiple leaders and wonders to inspect shared stats and games' },
    ],
  },
  {
    label: 'Bread & Circuses',
    count: 'news',
    pages: [
      { label: 'News', href: '/news/', description: 'Announcements from the maintainers, newest first', count: 'news' },
      { label: 'Nostradamus', href: '/nostradamus/', description: 'Predict the World Championship, round by round' },
      { label: 'Challenges', href: '/challenges/', description: 'Highscores, players, the weekly winners, and submitting yours' },
    ],
  },
  {
    label: 'Pulse',
    pages: [
      { label: 'Lobby & Standings', href: '/pulse/', description: 'Scheduled Superblitz matchmaking, live queue and seasonal standings' },
      { label: 'Rules & Rating Guide', href: '/pulse/info/', description: 'How TTA Pulse works: schedule, modes, 2v2 rules and GlickoD ratings' },
      { label: 'Games', href: '/pulse/games/', description: 'Every finished Pulse game, by season, mode and player, with replay codes' },
      { label: 'Stats', href: '/pulse/stats/', description: 'Games played, the busiest times of the week, and players per season' },
      { label: 'FAQ', href: '/pulse/faq/', description: 'Common questions about matchmaking, the Ready check, and rules' },
    ],
  },
  { label: 'Movies', href: '/movies/', pages: [], count: 'movies' },
];

/** Place is where a path sits: its section, and the menu page it is or is below (none for Home). */
export interface Place {
  section: NavSection;
  page?: NavPage;
}

/** Crumb is one step of a breadcrumb: a link, a section's name (no href), or the page itself (current). */
export interface Crumb {
  label: string;
  href?: string;
  current?: true;
}

function withSlash(path: string): string {
  return path.endsWith('/') ? path : `${path}/`;
}

/** placeOf returns the section and the most specific menu page a path is in, or undefined outside every section. */
export function placeOf(path: string): Place | undefined {
  const p = withSlash(path);
  if (p === '/') return { section: sections[0] };
  let best: Place | undefined;
  for (const section of sections) {
    if (section.href !== undefined && section.href !== '/' && p.startsWith(section.href)) return { section };
    for (const page of section.pages) {
      if (p.startsWith(page.href) && (best?.page === undefined || page.href.length > best.page.href.length)) best = { section, page };
    }
  }
  return best;
}

/** breadcrumb returns the trail from Home to a path's menu page, the page itself marked current; empty at Home and outside the sections. */
export function breadcrumb(path: string): Crumb[] {
  const place = placeOf(path);
  if (place?.page === undefined) return [];
  const page = withSlash(path) === place.page.href ? { label: place.page.label, current: true as const } : { label: place.page.label, href: place.page.href };
  return [{ label: 'Home', href: '/' }, { label: place.section.label }, page];
}

/** devSignOutHref returns where Cloudflare Access signs a tester out of the dev site, or null on any other host, where no Access stands in front. */
export function devSignOutHref(hostname: string): string | null {
  return hostname.startsWith('dev.') ? '/cdn-cgi/access/logout' : null;
}

/** countText writes a count for its badge: nothing for none, 99+ past 99. */
export function countText(n: number): string {
  if (n <= 0) return '';
  return n > 99 ? '99+' : String(n);
}
