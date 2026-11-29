import { describe, expect, it } from 'vitest';
import { videoTagValues } from '../api/schema';
import { videoTagGroups } from './video-tags';

describe('videoTagGroups', () => {
  it('holds every tag the API knows, each once', () => {
    expect(videoTagGroups.flatMap((g) => g.tags).sort()).toEqual([...videoTagValues].sort());
  });
});
