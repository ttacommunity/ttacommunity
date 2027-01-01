/** The button from a tournament's results or players to its own page here, with its rules, seasons and games. */
import { tr } from '@ttac/shared/i18n';
import { catalogueHref } from '../lib/catalogue-view';

/** CatalogueButton leads to the page of the tournament with this slug. */
export default function CatalogueButton({ slug }: { slug: string }) {
  return (
    <a className="btn-antique" href={catalogueHref(slug)}>
      {tr('Rules, seasons & games')} →
    </a>
  );
}
