/** The hook a part of a page asks whether to show itself, when it belongs to a feature admin can hide. */
import { fetchFor, myFeatures, type Audience } from '../lib/features';
import { useLoad } from './useLoad';

/** useFeature is who sees the feature and the fetch its requests go through, when this visitor sees it; null when they do not, while that is loading and when it cannot be read. */
export function useFeature(apiUrl: string, feature: string): { fetchFn: typeof fetch; audience: Audience } | null {
  const features = useLoad('features', () => myFeatures(apiUrl));
  const audience = features.kind === 'ready' ? features.data.get(feature) : undefined;
  return audience === undefined ? null : { fetchFn: fetchFor(audience), audience };
}
