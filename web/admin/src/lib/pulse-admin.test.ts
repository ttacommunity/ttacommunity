import { describe, expect, it } from 'vitest';
import { defaultSeasonDraft, seasonStatus, slugifySeason } from './pulse-admin';

describe('pulse admin helpers', () => {
  it.each([
    ['Test Season 0', 'test-season-0'],
    ['  Spring 2027 — Pulse! ', 'spring-2027-pulse'],
    ['Season_1', 'season-1'],
  ])('slugifySeason(%s) = %s', (input, want) => {
    expect(slugifySeason(input)).toBe(want);
  });

  it('classifies scheduled, active and ended seasons', () => {
    const s = { starts_at: '2026-12-01T00:00:00Z', ends_at: '2027-03-01T00:00:00Z' };
    expect(seasonStatus(s, Date.parse('2026-11-30T23:59:00Z'))).toBe('scheduled');
    expect(seasonStatus(s, Date.parse('2026-12-11T12:00:00Z'))).toBe('active');
    expect(seasonStatus(s, Date.parse('2027-03-01T00:00:00Z'))).toBe('ended');
  });

  it('creates a 3-month superBlitz/mix/digital default draft', () => {
    const d = defaultSeasonDraft(new Date(2026, 11, 11, 12, 30));
    expect(d.name).toBe('December 2026 season');
    expect(d.slug).toBe('december-2026-season');
    expect(d.speed).toBe('superBlitz');
    expect(d.cardSet).toBe('mix');
    expect(d.rules).toBe('digital');
    expect(d.seating2v2).toBe('random');
    expect(d.ratingModel).toBe('glicko2');
  });
});
