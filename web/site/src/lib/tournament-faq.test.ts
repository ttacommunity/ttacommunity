import { describe, expect, it } from 'vitest';
import type { CatalogueEntry, CatalogueGroup } from '@ttac/shared/ratings';
import { archived, faqHome, faqTournament, faqTournamentHref, inFaq, rulesOnPage, type TournamentFaq } from './tournament-faq';

const cge = { cge_tournament: 4753, name: 'Duel 2023', url: 'https://example.test/4753', description: '2-player matches.\nBest of three.' };

const faq: TournamentFaq = {
  sections: [{ slug: 'fair-play', title: 'Fair play', body: 'Be civil.' }],
  tournaments: [
    { slug: 'wimbledon', name: 'Wimbledon', group: 'Grand Slams', regulations: '- Knock-out', last_game: '2026-07-01' },
    { slug: 'us_open', name: 'US Open', group: '', regulations: '- Swiss', last_game: '2026-12-06' },
    { slug: 'french_open', name: 'French Open', group: 'Grand Slams', regulations: '', last_game: '2026-06-01' },
    { slug: 'duel', name: 'Duel', group: '', regulations: '', last_game: '2024-05-08', cge_rules: cge },
    { slug: 'new_cup', name: 'New Cup', group: '', regulations: '' },
  ],
};

describe('archived', () => {
  it.each([
    ['a last game over two years before today', '2024-12-27', true],
    ['a last game two years to the day before today', '2024-12-28', false],
    ['a recent last game', '2026-12-01', false],
    ['no game yet', undefined, false],
  ])('says %s is %s', (_, last, want) => {
    expect(archived(last, '2026-12-28')).toBe(want);
  });
});

describe('faqHome', () => {
  const home = faqHome(faq, '2026-12-28');
  it("keeps the FAQ's own sections, each at its slug", () => {
    expect(home.sections).toEqual([{ id: 'fair-play', title: 'Fair play', markdown: 'Be civil.' }]);
  });
  it('lists the active tournaments by group in the order they first come, those in none under Tournaments, each linking to its rules', () => {
    expect(home.active.map((g) => [g.title, g.tournaments.map((t) => t.name)])).toEqual([
      ['Grand Slams', ['Wimbledon', 'French Open']],
      ['Tournaments', ['US Open', 'New Cup']],
    ]);
    expect(home.active[0]?.tournaments[0]?.href).toBe('/tournaments/faq/?t=wimbledon');
  });
  it('lists the archived tournaments apart', () => {
    expect(home.archived).toEqual([{ name: 'Duel', href: '/tournaments/faq/?t=duel' }]);
  });
});

describe('faqTournament', () => {
  it("gives a tournament's name, group, the rules admin wrote and a link to its page", () => {
    expect(faqTournament(faq, 'wimbledon', '2026-12-28')).toEqual({
      name: 'Wimbledon',
      group: 'Grand Slams',
      archived: false,
      box: { markdown: '- Knock-out' },
      href: '/ratings/tournaments/?t=wimbledon',
    });
  });
  it("falls back on CGE's newest description where admin wrote none, and says when it is archived", () => {
    expect(faqTournament(faq, 'duel', '2026-12-28')).toMatchObject({
      archived: true,
      box: { lines: ['2-player matches.', 'Best of three.'], source: { name: 'Duel 2023', url: 'https://example.test/4753' } },
    });
  });
  it('gives no rules box when there is neither', () => {
    expect(faqTournament(faq, 'new_cup', '2026-12-28')?.box).toBeNull();
  });
  it('gives no group when it has its own name', () => {
    const own = { ...faq, tournaments: [{ slug: 'worlds', name: 'World Championship', group: 'World Championship', regulations: 'x' }] };
    expect(faqTournament(own, 'worlds', '2026-12-28')?.group).toBe('');
  });
  it('is null for a tournament the FAQ does not hold', () => {
    expect(faqTournament(faq, 'cge_4753', '2026-12-28')).toBeNull();
  });
});

const card = { icon: '', tagline: '', summary: '', subtitle: '', cadence: '' };

function entry(slug: string, parent: string, card_shown: boolean): CatalogueEntry {
  return { slug, name: slug, parent, card_shown, place: 1, seasons: 1, games: 1, players: 1, first_game: null, last_game: null, rankings: [], bracket: false, card };
}

function group(slug: string, parent: string, card_shown: boolean): CatalogueGroup {
  return { slug, name: slug, parent, card_shown, place: 1, card, players: 1 };
}

describe('inFaq', () => {
  // slams (shown) > inner (not shown itself) > wimbledon; hidden_top > cup; lone shown; stray not shown.
  const tree = {
    groups: [group('slams', '', true), group('inner', 'slams', false), group('hidden_top', '', false)],
    tournaments: [entry('wimbledon', 'inner', false), entry('cup', 'hidden_top', true), entry('lone', '', true), entry('stray', '', false)],
  };
  it.each([
    ['a tournament at the top, shown in the cards', 'lone', true],
    ['a tournament at the top, not shown in the cards', 'stray', false],
    ['a tournament under a shown top group, however deep', 'wimbledon', true],
    ['a tournament under a top group not shown', 'cup', false],
    ['a tournament the tree does not hold', 'cge_1', false],
  ])('says %s is %s', (_, slug, want) => {
    expect(inFaq(tree, slug)).toBe(want);
  });
});

describe('rulesOnPage', () => {
  const t = { slug: 'wimbledon', rules: [cge], regulations: '- Knock-out' };
  it.each([
    ['in the FAQ', true, { box: { markdown: '- Knock-out' }, faq: faqTournamentHref('wimbledon') }],
    ['outside the FAQ', false, { box: { markdown: '- Knock-out' }, faq: null }],
  ])('gives a tournament %s the same full rules as its FAQ page, and the link where it has one', (_, held, want) => {
    expect(rulesOnPage(t, held)).toEqual(want);
  });
  it("falls back to CGE's description, as its FAQ page does", () => {
    expect(rulesOnPage({ ...t, regulations: '' }, true)?.box).toEqual({ lines: ['2-player matches.', 'Best of three.'], source: { name: 'Duel 2023', url: 'https://example.test/4753' } });
  });
  it('gives nothing to a tournament with no rules at all', () => {
    expect(rulesOnPage({ slug: 'cge_1', rules: [] }, true)).toBeNull();
  });
});
