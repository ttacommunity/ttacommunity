/** A tournament page's links to who is playing in it now: nothing for a tournament with none, or while the feature is hidden. */
import Tr from '@ttac/shared/Tr';
import { currentTournaments } from '@ttac/shared/ratings';
import { currentHref, FEATURE } from '../lib/current-tournaments';
import { useFeature } from './useFeature';
import { useLoad } from './useLoad';

/** CurrentLinks follows the page header's other links, one for each of the tournament's on CGE's website that is not over. */
export default function CurrentLinks({ apiUrl, slug }: { apiUrl: string; slug: string }) {
  const feature = useFeature(apiUrl, FEATURE);
  const load = useLoad(FEATURE, feature === null ? null : () => currentTournaments(apiUrl, feature.fetchFn));
  if (load.kind !== 'ready') return null;
  return load.data
    .filter((t) => t.slug === slug)
    .map((t) => (
      <span key={t.cge_tournament}>
        {' · '}
        <Tr text="<1>Who is playing in {tournament}</1>" parts={[(words) => <a href={currentHref(t.cge_tournament)}>{words}</a>]} values={{ tournament: t.name }} />
      </span>
    ));
}
