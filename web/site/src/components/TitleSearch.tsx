/**
 * TitleSearch is a search box answered by the API: it searches when submitted, never per keystroke, and emptying it, or the ✕ beside it,
 * clears the search. With help, an ⓘ before it opens a sheet saying what it finds.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react';
import Sheet from '@ttac/shared/Sheet';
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
  const [opener, setOpener] = useState<HTMLElement | null>(null);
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
        <button type="button" className="btn-icon" title="What the search finds" aria-label="What the search finds" onClick={(e) => setOpener(e.currentTarget)}>
          ⓘ
        </button>
      )}
      {help !== undefined && opener !== null && <SearchHelp opener={opener} onClose={() => setOpener(null)}>{help}</SearchHelp>}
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
          title="Clear the search"
          aria-label="Clear the search"
          onClick={() => {
            setTyped('');
            if (value !== '') onSearch('');
          }}
        >
          ✕
        </button>
      )}
      <button type="submit" className="btn-antique">
        Search
      </button>
    </form>
  );
}

/** SearchHelp is the sheet the ⓘ opens. */
function SearchHelp({ opener, onClose, children }: { opener: HTMLElement; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <Sheet dialog={dialog} id="search-help" title="Searching" opener={opener} onClose={onClose}>
      <div className="sheet-body">{children}</div>
    </Sheet>
  );
}
