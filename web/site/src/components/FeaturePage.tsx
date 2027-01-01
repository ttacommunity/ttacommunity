/** A page of a feature admin can hide: its content for whoever sees the feature, and "not found" for anyone else. */
import { tr } from '@ttac/shared/i18n';
import Note from '@ttac/shared/Note';
import type { ReactNode } from 'react';
import { fetchFor, myFeatures } from '../lib/features';
import Message from './Message';
import { useLoad } from './useLoad';
import Waiting from './Waiting';

interface Props {
  apiUrl: string;
  /** The feature's key, as the api lists it. */
  feature: string;
  /** Draws the page, given the fetch its requests to the feature's routes go through. */
  children: (fetchFn: typeof fetch) => ReactNode;
}

export default function FeaturePage({ apiUrl, feature, children }: Props) {
  const features = useLoad('features', () => myFeatures(apiUrl));
  if (features.kind !== 'ready') return <Waiting load={features} what="this page" />;
  const audience = features.data.get(feature);
  if (audience === undefined) return <Message role="alert">{tr('There is no page here.')}</Message>;
  return (
    <>
      {audience === 'admins' && <Note>{tr('Only admins and organisers see this page.')}</Note>}
      {children(fetchFor(audience))}
    </>
  );
}
