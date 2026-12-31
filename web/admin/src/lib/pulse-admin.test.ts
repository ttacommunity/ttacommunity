import { describe, expect, it } from 'vitest';
import {
  defaultSeasonDraft,
  formatPulseBlockReason,
  formatPulseBlockScope,
  formatSealLeadDays,
  latestFutureSeasonEnd,
  parseSealLeadDays,
  parseSeasonEndDate,
  sealLeadOptionsFor,
  seasonStatus,
  slugifySeason,
  toDateTimeLocal,
} from './pulse-admin';

describe('pulse admin helpers', () => {
  it.each([
    ['Test Season 0', 'test-season-0'],
    ['  Spring 2027 — Pulse! ', 'spring-2027-pulse'],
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
    expect(d.sealLeadDays).toBe('14');
  });

  it.each([
    [0, 'At season end'],
    [1, '1 day'],
    [2, '2 days'],
    [7, '7 days (1 week)'],
    [14, '14 days (2 weeks)'],
    [21, '21 days (3 weeks)'],
    [28, '28 days (4 weeks)'],
  ])('formatSealLeadDays(%i) = %s', (days, want) => {
    expect(formatSealLeadDays(days)).toBe(want);
  });

  it('inserts custom seal lead days in sorted order', () => {
    const preset = sealLeadOptionsFor(14);
    expect(preset.filter((o) => o.value === 14)).toHaveLength(1);

    const custom = sealLeadOptionsFor(10);
    const values = custom.map((o) => o.value);
    expect(values).toContain(10);
    expect(values).toEqual([...values].sort((a, b) => a - b));
    expect(custom.find((o) => o.value === 10)?.label).toBe('10 days');
  });

  it.each([
    ['0', 0],
    [' 2 ', 2],
    ['90', 90],
    ['', null],
    ['-1', null],
    ['91', null],
    ['2.5', null],
  ])('parseSealLeadDays(%j) = %j', (raw, want) => {
    expect(parseSealLeadDays(raw)).toBe(want);
  });

  it.each([
    ['expansion_missing', 'Missing New Leaders & Wonders expansion'],
    ['player_not_linked', 'CGE account not linked / approved'],
    ['custom_code', 'custom_code'],
  ])('formatPulseBlockReason(%s) = %s', (reason, want) => {
    expect(formatPulseBlockReason(reason)).toBe(want);
  });

  it.each([
    ['', 'All seasons'],
    ['mix', 'Expansion / Mix seasons'],
    ['expansion', 'Expansion / Mix seasons'],
    ['original', 'original seasons'],
  ])('formatPulseBlockScope(%j) = %s', (cardSet, want) => {
    expect(formatPulseBlockScope(cardSet)).toBe(want);
  });

  it('validates edited season end dates against starts_at', () => {
    const start = '2026-12-23T08:06:00Z';
    const valid = parseSeasonEndDate('2027-01-01T12:00', start);
    expect(valid).toBe(new Date('2027-01-01T12:00').toISOString());
    expect(parseSeasonEndDate('', start)).toBeNull();
    expect(parseSeasonEndDate('not-a-date', start)).toBeNull();
    expect(parseSeasonEndDate('2026-12-20T00:00', start)).toBeNull();
    expect(parseSeasonEndDate(toDateTimeLocal(new Date(start)), start)).toBeNull();
  });

  it('chains defaultSeasonDraft after the latest future season end', () => {
    const now = new Date('2026-12-31T11:30:00Z');
    const ended = { name: 'Autumn', starts_at: '2026-09-01T00:00:00Z', ends_at: '2026-12-01T00:00:00Z' };
    const active = { name: 'Christmas Season', starts_at: '2026-12-23T08:06:00Z', ends_at: '2027-01-01T12:00:00Z' };
    const scheduled = { name: 'Winter Season', starts_at: '2027-01-01T12:00:00Z', ends_at: '2027-04-01T12:00:00Z' };

    expect(latestFutureSeasonEnd([ended], now)).toBeNull();
    expect(latestFutureSeasonEnd([ended, active], now)).toEqual({
      name: 'Christmas Season',
      endsAt: new Date('2027-01-01T12:00:00Z'),
    });
    expect(latestFutureSeasonEnd([ended, active, scheduled], now)).toEqual({
      name: 'Winter Season',
      endsAt: new Date('2027-04-01T12:00:00Z'),
    });

    const chained = defaultSeasonDraft(now, [ended, active]);
    expect(chained.startsLocal).toBe(toDateTimeLocal(new Date('2027-01-01T12:00:00Z')));
    const wantEnd = new Date('2027-01-01T12:00:00Z');
    wantEnd.setMonth(wantEnd.getMonth() + 3);
    expect(chained.endsLocal).toBe(toDateTimeLocal(wantEnd));
    expect(chained.name).toBe('January 2027 season');
    expect(chained.slug).toBe('january-2027-season');

    const fallback = defaultSeasonDraft(now, [ended]);
    expect(fallback.startsLocal).toBe(toDateTimeLocal(now));
  });
});
