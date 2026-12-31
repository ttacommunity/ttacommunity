/** The hook a part of a page asks whether to show itself, when it belongs to a feature admin can hide. */
import { fetchFor, myFeatures } from '../lib/features';
import { useLoad } from './useLoad';

/** useFeature is the fetch the feature's requests go through when this visitor sees the feature; null when they do not, while that is loading and when it cannot be read. */
export function useFeature(apiUrl: string, feature: string): { fetchFn: typeof fetch } | null {
  const features = useLoad('features', () => myFeatures(apiUrl));
  const audience = features.kind === 'ready' ? features.data.get(feature) : undefined;
  return audience === undefined ? null : { fetchFn: fetchFor(audience) };
}
