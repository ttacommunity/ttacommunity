/** The site's one player search: a field with suggestions as you type, for one name or a comma list. Its options are what it does, never how it looks or what it says, so every player search is the same. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useId, useRef, useState, type ReactElement } from 'react';
import type { LeaderboardRow } from '@ttac/shared/ratings';
import { meToOffer } from '../lib/account';
import { suggest } from '../lib/leaderboard-view';
import { TitleBadge } from './PlayerMarks';
import './PlayerSearch.css';

/** A player the box can suggest: their name, and the flag and title shown beside it where known. */
export type SearchPlayer = { name: string; country?: string | null; title?: LeaderboardRow['title'] };

/** OwnName is the reader's own-name button: their player (from useMyPlayer), what it does (adds them to a choice, or finds them on the page), and who is chosen already. */
export interface OwnName {
  player: string | null;
  does: 'add' | 'find';
  chosen?: readonly string[];
  /** What finding them does on a page with its own way to show a player, in place of filling in the box. */
  onPick?: (player: string) => void;
}

interface Props {
  players: readonly SearchPlayer[];
  value: string;
  /** Called with the term searched; in field mode the page's own form searches instead. */
  onSearch?: (term: string) => void;
  /** Empties the box after each search, for adding names one at a time. */
  clearOnSearch?: boolean;
  /** Field mode: the box is one field of the page's own form, sent under this name. */
  name?: string;
  /** Fill mode: one name, a field of the page's own form; onChange gets each edit and the name picked, and nothing is searched. */
  onChange?: (text: string) => void;
  /** The input's id, for the page's own label. */
  id?: string;
  /** Called when the box is focused, for a page that loads the players only once someone uses the box. */
  onFocus?: () => void;
  /** Disables the input and submit button when another filter overrides this box. */
  disabled?: boolean;
  /** Splits a multi-player input into the fixed prefix and the trailing token being typed; defaults to comma splitting. */
  splitTrailing?: (input: string) => { prefix: string; query: string };
  /** Puts a button beside the box that fills in the signed-in reader. */
  me?: OwnName;
}

/** flagEmoji turns a country code into its flag emoji, as upstream's suggestions show it. */
function flagEmoji(code: string | null | undefined): string {
  if (code == null || !/^[A-Z]{2}$/.test(code)) return '';
  return String.fromCodePoint(...[...code].map((c) => 127397 + c.charCodeAt(0)));
}

/** Highlighted shows a name with the typed part underlined, as text. */
function Highlighted({ name, query }: { name: string; query: string }) {
  const at = name.toLowerCase().indexOf(query.toLowerCase());
  if (query === '' || at < 0) return <>{name}</>;
  return (
    <>
      {name.slice(0, at)}
      <span className="suggestion-match">{name.slice(at, at + query.length)}</span>
      {name.slice(at + query.length)}
    </>
  );
}

/** PlayerSearch searches on Enter or 🔍, and fills in a suggestion when one is picked; in field mode, Enter or 🔍 submits the page's form. */
export default function PlayerSearch({
  players,
  value,
  onSearch,
  clearOnSearch = false,
  name,
  onChange,
  id,
  onFocus,
  disabled = false,
  splitTrailing,
  me,
}: Props) {
  const fill = onChange !== undefined && onSearch === undefined;
  const field = name !== undefined;
  const input = useRef<HTMLInputElement>(null);
  const [text, setText] = useState(value);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const listId = useId();
  const trailing = splitTrailing ? splitTrailing(text) : null;
  const rawQuery = trailing !== null ? trailing.query : (text.split(',').pop() ?? '').trim();
  const highlightQuery = rawQuery.startsWith('-') || rawQuery.startsWith('!') ? rawQuery.slice(1).trim() : rawQuery;
  const found = open && !disabled ? suggest(players, trailing !== null ? trailing.query : text) : [];

  useEffect(() => setText(value), [value]);

  const search = (term: string) => {
    onSearch?.(term);
    if (clearOnSearch) setText('');
  };

  const pick = (pickedName: string) => {
    if (fill) {
      setText(pickedName);
      setOpen(false);
      onChange?.(pickedName);
      return;
    }
    let term: string;
    if (trailing !== null) {
      const prefix = trailing.query.startsWith('-') ? '-' : trailing.query.startsWith('!') ? '!' : '';
      term = `${trailing.prefix}${prefix}${pickedName}`.trim();
    } else {
      const parts = text.split(',');
      const last = parts[parts.length - 1].trim();
      const prefix = last.startsWith('-') ? '-' : last.startsWith('!') ? '!' : '';
      const item = `${prefix}${pickedName}`;
      parts[parts.length - 1] = parts.length > 1 ? ` ${item}` : item;
      term = parts.join(',').trim();
    }
    setText(term);
    onChange?.(term);
    setOpen(false);
    if (field && input.current !== null) {
      input.current.value = term;
      input.current.form?.requestSubmit();
    } else search(term);
  };

  const mine = me === undefined ? null : meToOffer(me.player, players, me.chosen);
  const pickMe = (player: string) => {
    setOpen(false);
    if (me?.onPick !== undefined) {
      me.onPick(player);
      return;
    }
    if (!clearOnSearch) setText(player);
    onChange?.(player);
    if (onSearch !== undefined) search(player);
  };
  const withMe = (search: ReactElement) =>
    mine === null || me === undefined ? (
      search
    ) : (
      <div className="search-and-me">
        {search}
        <button type="button" className="btn-antique" disabled={disabled} onClick={() => pickMe(mine)}>
          {me.does === 'add' ? tr('Add me') : tr('Find me')}
        </button>
      </div>
    );

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (found.length === 0) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const step = e.key === 'ArrowDown' ? 1 : -1;
      setActive((i) => (i + step + found.length) % found.length);
    } else if ((e.key === 'Enter' || e.key === 'Tab') && active >= 0) {
      e.preventDefault();
      pick(found[active].name);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      setOpen(false);
    }
  };

  const box = (
    <div className="search-input-wrapper">
      <input
        type="text"
        ref={input}
        id={id}
        name={name}
        className="input-antique"
        placeholder={tr('Search player ...')}
        title={fill ? undefined : tr('Separate multiple names with commas.')}
        aria-label={id === undefined ? tr('Search player') : undefined}
        autoComplete="off"
        enterKeyHint="search"
        role="combobox"
        aria-expanded={found.length > 0}
        aria-controls={listId}
        aria-activedescendant={active >= 0 && found.length > 0 ? `${listId}-${active}` : undefined}
        value={text}
        disabled={disabled}
        onChange={(e) => {
          setText(e.target.value);
          onChange?.(e.target.value);
          setOpen(true);
          setActive(-1);
        }}
        onFocus={() => {
          setOpen(true);
          onFocus?.();
        }}
        onBlur={() => setOpen(false)}
        onKeyDown={onKeyDown}
      />
      {fill ? (
        <span className="btn-icon search-submit search-icon" aria-hidden="true">
          🔍
        </span>
      ) : (
        <button type="submit" className="btn-icon search-submit" title={tr('Search')} aria-label={tr('Search')} disabled={disabled}>
          🔍
        </button>
      )}
      {found.length > 0 && (
        <div className="suggestions">
          <div id={listId} role="listbox" aria-label={tr('Players')}>
          {found.map((p, i) => (
            <div
              key={p.name}
              id={`${listId}-${i}`}
              role="option"
              tabIndex={-1}
              aria-selected={i === active}
              className={i === active ? 'suggestion active' : 'suggestion'}
              onMouseEnter={() => setActive(i)}
              onMouseDown={(e) => {
                e.preventDefault();
                pick(p.name);
              }}
            >
              <span className="suggestion-label">
                {flagEmoji(p.country) && <span className="flag-icon">{flagEmoji(p.country)}</span>}
                <span className="suggestion-name">
                  <Highlighted name={p.name} query={highlightQuery} />
                </span>
              </span>
              {p.title && <TitleBadge title={p.title} />}
            </div>
          ))}
          </div>
          <div className="suggestions-hint" aria-hidden="true">
            <span>&uarr;&darr; {tr('navigate')}</span>
            <span>&crarr; {tr('select')}</span>
            <span>ESC {tr('close')}</span>
          </div>
        </div>
      )}
    </div>
  );
  if (field || fill) return withMe(box);
  return withMe(
    <form
      className="search-form"
      role="search"
      onSubmit={(e) => {
        e.preventDefault();
        setOpen(false);
        search(text.trim());
      }}
    >
      {box}
      {value !== '' && !disabled && (
        <button
          type="button"
          className="btn-icon"
          title={tr('Clear search')}
          onClick={() => {
            setText('');
            onChange?.('');
            onSearch?.('');
          }}
        >
          ✕
        </button>
      )}
    </form>,
  );
}
