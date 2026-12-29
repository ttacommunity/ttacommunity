import { describe, expect, it } from 'vitest';
import { BLANK, pickable, podiumOf, rulesetChanged, rulesetSummary, savedRuleset, settingOf, tiesOf, withPodium, withTies, type Ruleset } from './rulesets';

const DUEL: Ruleset = {
  id: 2, name: 'Duels', description: '', podium: 'top_group', rank_by: 'matches', tiebreak_2p: '', tiebreak_3p_plus: '', team_tiebreaks: null, level_places: 'shared', used_by: ['Duel Cup', 'Fjord Cup 2023'],
};
const SWISS: Ruleset = {
  id: 5, name: 'Swiss', description: '', podium: 'all_stages', rank_by: 'points', tiebreak_2p: null, tiebreak_3p_plus: null, team_tiebreaks: null, level_places: 'open', used_by: [],
};

describe('rulesets', () => {
  it.each([
    ['a top group by matches', DUEL, "The last stage's top group · by matches won · no tiebreakers · level players share the place"],
    ['every stage, ranked by points alone', SWISS, 'Points over every stage · level players wait for a ruling'],
    ["a final on CGE's tiebreakers", { ...DUEL, podium: 'final_stage' as const, rank_by: 'points' as const, tiebreak_2p: null, tiebreak_3p_plus: null, level_places: 'open' as const },
      "The final · by points · CGE's tiebreakers for the stage · level players wait for a ruling"],
    ['its own tiebreakers', { ...DUEL, rank_by: 'points' as const, tiebreak_2p: 'duelPositionsComparison, winnerScore', tiebreak_3p_plus: 'winnerScore' },
      "The last stage's top group · by points · two level: head-to-head, then winner score; more: winner score · level players share the place"],
    ['one list of tiebreakers for any number level',
      { ...DUEL, rank_by: 'points' as const, tiebreak_2p: 'wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel', tiebreak_3p_plus: 'wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel' },
      "The last stage's top group · by points · wins, wins against each other, fewer time-outs, then culture difference · level players share the place"],
    ["the teams' points", { ...SWISS, podium: 'team_points' as const, team_tiebreaks: 'weakerPlayer, headToHead, cultureShare' },
      "The teams' points · level teams: the weaker player's points, head-to-head, then share of culture"],
    ['no podium from games', { ...SWISS, podium: 'recorded' as const }, "The organisers' recorded podium"],
  ])('says in a line how it ranks: %s', (_name, r, want) => {
    expect(rulesetSummary(r)).toBe(want);
  });

  it('keeps ranking by matches and tiebreakers only where the podium is a final or a top group', () => {
    expect(withPodium(settingOf(DUEL), 'final_stage')).toMatchObject({ podium: 'final_stage', rank_by: 'matches', tiebreak_2p: '' });
    expect(withPodium(settingOf(DUEL), 'all_stages')).toMatchObject({ podium: 'all_stages', rank_by: 'points', tiebreak_2p: null, tiebreak_3p_plus: null });
  });

  it("splits level teams only where the podium is the teams' points", () => {
    const teams = withPodium(settingOf(DUEL), 'team_points');
    expect(teams).toMatchObject({ podium: 'team_points', rank_by: 'points', tiebreak_2p: null, team_tiebreaks: '' });
    expect(withPodium(teams, 'final_stage').team_tiebreaks).toBeNull();
  });

  it.each(['cge', 'none', 'own'] as const)('sets how ties are split, and reads it back: %s', (ties) => {
    expect(tiesOf(withTies(BLANK, ties))).toBe(ties);
  });

  it.each([
    ['nothing', {}, false],
    ['a space after the name', { name: 'Duels ' }, false],
    ['the name', { name: 'Ladders' }, true],
    ['who shares', { level_places: 'open' as const }, true],
    ['the name emptied', { name: ' ' }, false],
  ])('can be saved once something changed and it has a name: %s', (_name, change, want) => {
    expect(rulesetChanged(settingOf(DUEL), { ...settingOf(DUEL), ...change })).toBe(want);
  });

  it.each([
    ['used by several', DUEL, 'Saved Duels. Duel Cup and Fjord Cup 2023 follow it from the next engine run.'],
    ['used by one', { ...DUEL, used_by: ['Duel Cup'] }, 'Saved Duels. Duel Cup follows it from the next engine run.'],
    ['used by many', { ...DUEL, used_by: ['A', 'B', 'C', 'D', 'E', 'F', 'G'] }, 'Saved Duels. 7 tournaments and seasons follow it from the next engine run.'],
    ['used by none', SWISS, 'Saved Swiss. Nothing uses it yet: choose it in a tournament’s settings.'],
  ])('says what a save changes: %s', (_name, r, want) => {
    expect(savedRuleset(r.name, r.used_by)).toBe(want);
  });

  it.each([
    ["the tournament's", { ruleset_id: 2 }, { ruleset_id: null }, 'top_group'],
    ["the season's own", { ruleset_id: 2 }, { ruleset_id: 5 }, 'all_stages'],
    ['none chosen', { ruleset_id: null }, undefined, undefined],
  ])('finds where a podium comes from: %s', (_name, t, season, want) => {
    expect(podiumOf([DUEL, SWISS], t, season)).toBe(want);
  });

  it('offers no ruleset first, then each by name', () => {
    expect(pickable([DUEL, SWISS], 'None')).toEqual([{ value: '0', label: 'None' }, { value: '2', label: 'Duels' }, { value: '5', label: 'Swiss' }]);
  });
});
