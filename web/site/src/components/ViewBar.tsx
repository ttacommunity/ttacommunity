/** A page's bar of view choices above its content: the format and the like on the left, the Options button at the right. */
import { tr } from '@ttac/shared/i18n';
import type { ReactNode } from 'react';
import type { Format } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import { formatName } from '../lib/leaderboard-display';
import { FORMATS } from '../lib/leaderboard-view';
import type { Link } from '../lib/navigate';
import './ViewBar.css';

/**
 * ViewBar holds a page's view choices in one full-width bar; actions (a search, the Options button) keep together at its right,
 * or on the next line when the bar is narrow; chosen (the filters chosen, as chips) is a line of its own at the bottom, or the
 * whole bar when the page has no choices in it.
 */
export default function ViewBar({ children, actions, chosen }: { children?: ReactNode; actions?: ReactNode; chosen?: ReactNode }) {
  return (
    <div className="view-bar">
      {children}
      {actions !== undefined && <div className="view-bar-actions">{actions}</div>}
      {chosen !== undefined && (
        <div className="view-bar-chosen" aria-label={tr('Chosen filters')}>
          {chosen}
        </div>
      )}
    </div>
  );
}

interface FormatProps {
  value: Format;
  /** Each format as a link, or else a button calling onChange. */
  link?: (format: Format) => Link;
  onChange?: (format: Format) => void;
  /** What choosing a format shows, for its tooltip: "View <what> for 3-Player"; none gives no tooltip. */
  what?: string;
}

/** FormatPick is a ViewBar's "Format:" choice of all formats or one player count. */
export function FormatPick({ value, link, onChange, what }: FormatProps) {
  return (
    <Segmented
      label={tr('Format')}
      prefix={<span className="view-bar-label">{tr('Format:')}</span>}
      fill
      options={FORMATS.map((f) => ({ value: f, label: formatName(f), tooltip: what === undefined ? undefined : tr(`View ${what} for {format}`, { format: formatName(f) }) }))}
      value={value}
      link={link}
      onChange={onChange}
    />
  );
}

interface YearProps {
  /** The years to offer, newest first. */
  years: readonly number[];
  /** The year chosen, or null for all time. */
  value: number | null;
  onChange: (year: number | null) => void;
}

/** YearPick is a ViewBar's "Year:" drop-down of All time and each year given. */
export function YearPick({ years, value, onChange }: YearProps) {
  return (
    <label>
      <span className="view-bar-label">{tr('Year:')}</span>
      <select className="input-antique" value={value ?? ''} onChange={(e) => onChange(e.target.value === '' ? null : Number(e.target.value))}>
        <option value="">{tr('All time')}</option>
        {years.map((y) => (
          <option key={y} value={y}>
            {y}
          </option>
        ))}
      </select>
    </label>
  );
}
