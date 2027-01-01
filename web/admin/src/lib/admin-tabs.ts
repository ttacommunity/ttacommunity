/** The admin page's tabs: which a role sees, and which one the address opens. Rating runs sit in Data. */

export type Role = 'admin' | 'organiser';
export type TabKey = 'tournaments' | 'cards' | 'rulesets' | 'faq' | 'community' | 'blitz' | 'seeding' | 'signups' | 'pulse' | 'nostradamus' | 'challenges' | 'members' | 'feedback' | 'data' | 'movies' | 'images' | 'news' | 'titles' | 'admins' | 'notifications' | 'bot' | 'features' | 'audit';

/** TABS are admin's tabs in order; adminOnly ones an organiser does not see. */
export const TABS: { key: TabKey; label: string; adminOnly: boolean }[] = [
  { key: 'tournaments', label: 'Tournaments', adminOnly: false },
  { key: 'cards', label: 'Card order', adminOnly: false },
  { key: 'rulesets', label: 'Rulesets', adminOnly: true },
  { key: 'faq', label: 'Tournaments FAQ', adminOnly: true },
  { key: 'community', label: 'Community', adminOnly: true },
  { key: 'blitz', label: 'Blitz', adminOnly: false },
  { key: 'seeding', label: 'Seeding', adminOnly: false },
  { key: 'signups', label: 'Sign-ups', adminOnly: false },
  { key: 'pulse', label: 'Pulse', adminOnly: false },
  { key: 'challenges', label: 'Challenges', adminOnly: false },
  { key: 'nostradamus', label: 'Nostradamus', adminOnly: false },
  { key: 'members', label: 'Members', adminOnly: false },
  { key: 'feedback', label: 'Feedback', adminOnly: false },
  { key: 'data', label: 'Data', adminOnly: false },
  { key: 'movies', label: 'Movies', adminOnly: true },
  { key: 'images', label: 'Images', adminOnly: false },
  { key: 'news', label: 'News', adminOnly: true },
  { key: 'titles', label: 'Titles & badges', adminOnly: true },
  { key: 'admins', label: 'Admins', adminOnly: true },
  { key: 'notifications', label: 'Notifications', adminOnly: true },
  { key: 'bot', label: 'Discord bot', adminOnly: true },
  { key: 'features', label: 'Features', adminOnly: true },
  { key: 'audit', label: 'Audit', adminOnly: true },
];

/** GROUPS are the header's menus, each holding tabs in TABS's order. */
const GROUPS: { label: string; tabs: TabKey[] }[] = [
  { label: 'Tournaments', tabs: ['tournaments', 'cards', 'rulesets', 'faq', 'community', 'blitz', 'seeding', 'signups', 'pulse'] },
  { label: 'Bread & Circuses', tabs: ['challenges', 'nostradamus'] },
  { label: 'Players', tabs: ['members', 'feedback', 'titles'] },
  { label: 'Site', tabs: ['data', 'movies', 'images', 'news', 'admins', 'notifications', 'bot', 'features', 'audit'] },
];

/** groupsFor returns the header's menus holding the given tabs, each with the total of its tabs' counts; a menu left with no tab is dropped. */
export function groupsFor(tabs: typeof TABS, counts: Partial<Record<TabKey, number>>): { label: string; tabs: typeof TABS; count: number }[] {
  return GROUPS.map((g) => {
    const held = tabs.filter((t) => g.tabs.includes(t.key));
    return { label: g.label, tabs: held, count: held.reduce((n, t) => n + (counts[t.key] ?? 0), 0) };
  }).filter((g) => g.tabs.length > 0);
}

/** tabsFor returns the tabs role sees. */
export function tabsFor(role: Role): typeof TABS {
  return TABS.filter((t) => role === 'admin' || !t.adminOnly);
}

// Tabs folded into others: their old addresses open where they went.
const MOVED: Record<string, string> = { '#runs': '#data', '#games': '#data', '#standings': '#data', '#card-sprites': '#data', '#card-import': '#data', '#replay-codes': '#data', '#signins': '#members' };

/** tabFrom returns the tab the address's hash names, when role sees it, else Tournaments; #runs, #games and #standings open Data (dataTabFrom picks the sub tab) and #signins Members, where they went. */
export function tabFrom(hash: string, role: Role): TabKey {
  const named = MOVED[hash] ?? hash;
  return tabsFor(role).find((t) => `#${t.key}` === named)?.key ?? 'tournaments';
}

export type Panel = 'tournaments' | 'cards' | 'rulesets' | 'faq' | 'community' | 'blitz' | 'seeding' | 'signups' | 'pulse' | 'nostradamus' | 'challenges' | 'members' | 'feedback' | 'data' | 'games' | 'runs' | 'standings' | 'card-import' | 'replay-codes' | 'card-sprites' | 'movies' | 'images' | 'news' | 'titles' | 'badges' | 'admins' | 'notifications' | 'bot' | 'features' | 'audit';

/** panelsFor returns the panels a tab shows role, in order: rating runs, replay codes, card import and card sprites only to an admin. Data shows its panels as sub tabs (dataTabs). */
export function panelsFor(tab: TabKey, role: Role): Panel[] {
  if (tab === 'data') return role === 'admin' ? ['data', 'runs', 'games', 'standings', 'replay-codes', 'card-import', 'card-sprites'] : ['data', 'games', 'standings'];
  if (tab === 'titles') return ['titles', 'badges'];
  return [tab];
}

/** DATA_TABS name each of Data's panels as a sub tab, with the address (hash) that opens it. */
const DATA_TABS: Partial<Record<Panel, { hash: string; label: string }>> = {
  data: { hash: 'data', label: 'Summary' },
  runs: { hash: 'runs', label: 'Runs' },
  games: { hash: 'games', label: 'Games' },
  standings: { hash: 'standings', label: 'Standings check' },
  'replay-codes': { hash: 'replay-codes', label: 'Replay codes' },
  'card-import': { hash: 'card-import', label: 'Import cards' },
  'card-sprites': { hash: 'card-sprites', label: 'Card sprites' },
};

/** dataTabs are the Data tab's sub tabs role sees, in order, each its panel, label and address. */
export function dataTabs(role: Role): { panel: Panel; hash: string; label: string }[] {
  return panelsFor('data', role).flatMap((p) => {
    const t = DATA_TABS[p];
    return t === undefined ? [] : [{ panel: p, ...t }];
  });
}

/** dataTabFrom returns the Data sub tab the address's hash names, when role sees it, else the summary. */
export function dataTabFrom(hash: string, role: Role): Panel {
  return dataTabs(role).find((t) => `#${t.hash}` === hash)?.panel ?? 'data';
}

/** siteUrlFor returns the public Community Hub URL matching the admin host: localhost/127.0.0.1 for local dev, dev.ttacommunity.org for dev admin, else the production hub. */
export function siteUrlFor(hostname: string = ''): string {
  if (hostname === '127.0.0.1' || hostname === 'localhost') return 'http://127.0.0.1:4321';
  if (hostname.startsWith('dev.') || hostname.includes('ttacommunity-dev')) return 'https://dev.ttacommunity.org';
  return 'https://ttacommunity.org';
}

/** signOutHref returns where Cloudflare Access signs this host's admin out, or null where no Access stands in front (local dev, or before the browser knows the host). */
export function signOutHref(hostname: string = ''): string | null {
  if (hostname === '' || hostname === '127.0.0.1' || hostname === 'localhost') return null;
  return '/cdn-cgi/access/logout';
}
