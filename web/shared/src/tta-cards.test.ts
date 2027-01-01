import { describe, expect, it } from 'vitest';
import { ALL_STAT_CARDS, AGES, SKIPPED_CARDS, TTA_CARDS, cardById, isSkippedCard, skippedCardFor, statCardById } from './tta-cards';

describe('tta-cards skipped entries', () => {
  it('keeps TTA_CARDS limited to the 80 real cards and adds 8 skipped entries', () => {
    expect(TTA_CARDS).toHaveLength(80);
    expect(SKIPPED_CARDS).toHaveLength(8);
    expect(ALL_STAT_CARDS).toHaveLength(88);
  });

  it('resolves skipped entries through statCardById but not cardById', () => {
    expect(cardById('none_wonder_a')).toBeUndefined();
    expect(statCardById('none_wonder_a')?.name).toBe('No Age A Wonder');
    expect(statCardById('moses')?.name).toBe('Moses');
    expect(isSkippedCard('none_wonder_a')).toBe(true);
    expect(isSkippedCard('moses')).toBe(false);
  });

  it.each(AGES.flatMap((age) => (['leader', 'wonder'] as const).map((kind) => [kind, age] as const)))(
    'maps %s age %s to a skipped entry',
    (kind, age) => {
      const entry = skippedCardFor(kind, age);
      expect(entry?.kind).toBe(kind);
      expect(entry?.age).toBe(age);
      expect(entry?.skipped).toBe(true);
    },
  );
});
