/** Spoiler covers' buttons: one that hides or reveals every item of a list, and one for a single item. */

interface Spoiler {
  shown: boolean;
  /** What the button hides or reveals, as its title says it: "match scores", "podium". */
  what: string;
  onToggle: () => void;
}

/** SpoilerButton hides or reveals every item in a list at once. */
export function SpoilerButton({ shown, what, onToggle }: Spoiler) {
  return (
    <button type="button" className="btn-antique" onClick={onToggle} title={`${shown ? 'Hide' : 'Reveal'} all ${what}`}>
      {shown ? '👁️ Spoilers: Shown' : '🔒 Spoilers: Hidden'}
    </button>
  );
}

/** RevealButton hides or reveals one item. */
export function RevealButton({ shown, what, onToggle }: Spoiler) {
  const label = `${shown ? 'Hide' : 'Reveal'} ${what}`;
  return (
    <button type="button" className="btn-quiet btn-compact" onClick={onToggle} title={label} aria-label={label}>
      {shown ? 'Hide' : 'Reveal'}
    </button>
  );
}
