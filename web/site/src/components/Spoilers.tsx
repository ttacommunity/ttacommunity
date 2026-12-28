/** Spoiler covers' buttons: one that hides or reveals results on the whole site, and one for a single item. */
import { tr } from '@ttac/shared/i18n';
import { toggleSpoilers, useSpoilers } from './useSpoilers';

/** SpoilerButton hides or reveals results everywhere on the site, and the browser remembers it. */
export function SpoilerButton() {
  const shown = useSpoilers();
  return (
    <button type="button" className="btn-antique" onClick={toggleSpoilers} title={tr(shown ? 'Hide results everywhere on the site' : 'Reveal results everywhere on the site')}>
      {shown ? `👁️ ${tr('Spoilers: Shown')}` : `🔒 ${tr('Spoilers: Hidden')}`}
    </button>
  );
}

interface Reveal {
  shown: boolean;
  /** What the button hides or reveals, as its title says it: "scores", "podium". */
  what: string;
  onToggle: () => void;
}

/** RevealButton hides or reveals one item. */
export function RevealButton({ shown, what, onToggle }: Reveal) {
  const label = tr(`${shown ? 'Hide' : 'Reveal'} ${what}`);
  return (
    <button type="button" className="btn-quiet btn-compact" onClick={onToggle} title={label} aria-label={label}>
      {tr(shown ? 'Hide' : 'Reveal')}
    </button>
  );
}
