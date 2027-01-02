import { describe, expect, it } from 'vitest';
import { cgeChange, cgeNote, cgeOptions } from './blitz-cge';

const choices = [
  { cge_tournament: 6033, name: 'US Open' },
  { cge_tournament: 6084, name: 'Winter Cup' },
];

describe('cgeNote', () => {
  it.each([
    { name: 'linked', linked: 6033, rounds: 0, want: 'Players confirm their place on the site from stage 1 of US Open on CGE, and CGE decides who is in.' },
    { name: 'not linked', linked: null, rounds: 0, want: 'Not linked: players sign up on the site. Link a CGE tournament for them to confirm their place from its stage 1 instead.' },
    { name: 'linked to one whose name was never read', linked: 7000, rounds: 0, want: 'Players confirm their place on the site from stage 1 of CGE tournament 7000 on CGE, and CGE decides who is in.' },
    { name: 'a round paired', linked: 6033, rounds: 1, want: 'Round 1 is paired, so the CGE tournament no longer changes.' },
  ])('says it when $name', ({ linked, rounds, want }) => {
    expect(cgeNote({ cge_tournament: linked, choices, running: false }, rounds)).toBe(want);
  });
});

describe('cgeChange', () => {
  it.each([
    { name: 'a tournament chosen links it', chosen: '6084', linked: 6033, want: { kind: 'link', cge_tournament: 6084 } },
    { name: 'none chosen unlinks', chosen: '', linked: 6033, want: { kind: 'unlink' } },
    { name: 'the linked one again changes nothing', chosen: '6033', linked: 6033, want: null },
    { name: 'none while unlinked changes nothing', chosen: '', linked: null, want: null },
  ])('$name', ({ chosen, linked, want }) => {
    expect(cgeChange(chosen, linked)).toEqual(want);
  });
});

describe('cgeOptions', () => {
  it.each([
    { name: 'the choices, with the one linked among them', linked: 6033, want: ['US Open', 'Winter Cup'] },
    { name: 'the one linked added, by id, when its name was never read', linked: 7000, want: ['US Open', 'Winter Cup', 'CGE tournament 7000'] },
    { name: 'the choices alone when not linked', linked: null, want: ['US Open', 'Winter Cup'] },
  ])('offers $name', ({ linked, want }) => {
    expect(cgeOptions({ cge_tournament: linked, choices, running: false }).map((o) => o.name)).toEqual(want);
  });
});
