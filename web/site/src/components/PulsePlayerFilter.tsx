/** The player filter above a list of Pulse games: one player or several, any of them or all together, and the reader's own games. */
import { tr } from '@ttac/shared/i18n';
import { ColumnNote } from '@ttac/shared/Tip';
import { useEffect, useMemo, useRef, useState } from 'react';
import { resolvePulsePlayerFilter, splitPulseFilterTrailing, type ParsedPlayerFilter } from '../lib/pulse';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import './PulsePlayerFilter.css';

const TYPING_PAUSE_MS = 300;

interface Box {
  value: string;
  /** The signed-in member's player name; null when signed out or unlinked. */
  me: string | null;
  mine: boolean;
  onType: (text: string) => void;
  onSearch: (text: string) => void;
  onMine: () => void;
}

/** usePulsePlayerFilter keeps what is typed and chosen: filter is the names to ask the API for, found among names, and box what PulsePlayerFilter shows. onChange is called when the filter changes. */
export function usePulsePlayerFilter(names: readonly string[], me: string | null, onChange: () => void): { filter: ParsedPlayerFilter; box: Box } {
  const [typed, setTyped] = useState('');
  const [applied, setApplied] = useState('');
  const [mine, setMine] = useState(false);
  const changed = useRef(onChange);
  useEffect(() => {
    changed.current = onChange;
  });

  useEffect(() => {
    if (applied === typed) return;
    const id = window.setTimeout(() => {
      setApplied(typed);
      changed.current();
    }, TYPING_PAUSE_MS);
    return () => window.clearTimeout(id);
  }, [typed, applied]);

  const onlyMe = mine && me !== null && me !== '';
  const filter = useMemo(() => (onlyMe ? { players: [me], matchAll: false } : resolvePulsePlayerFilter(applied, names)), [onlyMe, me, applied, names]);
  const box: Box = {
    value: onlyMe ? me : typed,
    me,
    mine: onlyMe,
    onType: setTyped,
    onSearch: (text) => {
      setTyped(text);
      setApplied(text);
      onChange();
    },
    onMine: () => {
      setMine(!mine);
      onChange();
    },
  };
  return { filter, box };
}

/** PulsePlayerFilter shows the search over players, its help, and the My games button. */
export default function PulsePlayerFilter({ players, value, me, mine, onType, onSearch, onMine }: Box & { players: readonly SearchPlayer[] }) {
  const help = tr('Filter by player name. Separate multiple names with commas (Alice, Bob) to show games with any of them. Use "and" or "+" (Alice and Bob, Alice + Bob) to show games where all of them played together.');
  return (
    <div className="pulse-matches-filters">
      <div className="pulse-player-filter" title={help}>
        <PlayerSearch players={players} value={value} disabled={mine} splitTrailing={splitPulseFilterTrailing} onChange={onType} onSearch={onSearch} />
        <ColumnNote note={help} />
      </div>
      <button
        type="button"
        className={mine ? 'btn-antique' : 'btn-quiet'}
        aria-pressed={mine}
        disabled={!me}
        title={me ? tr('Show only matches played by {name}', { name: me }) : tr('Sign in and link your TTA account to filter to your own games')}
        onClick={onMine}
      >
        {tr('My games')}
      </button>
    </div>
  );
}
