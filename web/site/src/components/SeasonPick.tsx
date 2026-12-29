/** SeasonPick picks one of a tournament's seasons, newest first, for a panel's title row, or a ViewBar with its name before it; with only one season it names it, and one with no label is the whole season. */
import { tr } from '@ttac/shared/i18n';
import { seasonName } from '../lib/catalogue-view';

interface Props {
  id: string;
  seasons: readonly { label: string }[];
  value: string;
  word: string;
  /** Whether it is a choice in a ViewBar, which names its choices. */
  inBar?: boolean;
  onChange: (label: string) => void;
}

export default function SeasonPick({ id, seasons, value, word, inBar = false, onChange }: Props) {
  if (seasons.length <= 1) return <span className="tag">{seasonName(value, word)}</span>;
  return (
    <label>
      <span className={inBar ? 'view-bar-label' : 'visually-hidden'}>{tr(word)}</span>
      <select id={id} className="input-antique" value={value} onChange={(e) => onChange(e.target.value)}>
        {[...seasons].reverse().map((x) => (
          <option key={x.label} value={x.label}>
            {x.label === '' ? tr('Whole season') : seasonName(x.label, word)}
          </option>
        ))}
      </select>
    </label>
  );
}
