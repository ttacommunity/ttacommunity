/**
 * TitleSearch is a search box answered by the API: it searches when submitted, never per keystroke, and emptying it, or the ✕ beside it,
 * clears the search. With help, an ⓘ before it opens a sheet saying what it finds.
 */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState, type ReactNode } from 'react';
import HelpButton from './HelpButton';
import './TitleSearch.css';

interface Props {
  /** What it searches, for screen readers, such as "Search video titles". */
  label: string;
  /** The search in force. */
  value: string;
  onSearch: (text: string) => void;
  /** What the search finds, with examples, shown by the ⓘ. */
  help?: ReactNode;
}

export default function TitleSearch({ label, value, onSearch, help }: Props) {
  const [typed, setTyped] = useState(value);
  useEffect(() => setTyped(value), [value]);
  return (
    <form
      role="search"
      className="title-search"
      onSubmit={(e) => {
        e.preventDefault();
        onSearch(typed);
      }}
    >
      {help !== undefined && (
        <HelpButton label={tr('What the search finds')} title={tr('Searching')} id="search-help">
          {help}
        </HelpButton>
      )}
      <input
        type="text"
        className="input-antique"
        aria-label={label}
        maxLength={100}
        enterKeyHint="search"
        value={typed}
        onChange={(e) => {
          setTyped(e.target.value);
          if (e.target.value === '' && value !== '') onSearch('');
        }}
      />
      {typed !== '' && (
        <button
          type="button"
          className="btn-icon"
          title={tr('Clear the search')}
          aria-label={tr('Clear the search')}
          onClick={() => {
            setTyped('');
            if (value !== '') onSearch('');
          }}
        >
          ✕
        </button>
      )}
      <button type="submit" className="btn-antique">
        {tr('Search')}
      </button>
    </form>
  );
}
