/** Text with a note: the site's tooltip shows the note on hover and keyboard focus, and screen readers read it as the text's description. */
import { tr } from './i18n';
import { useId, type ReactNode } from 'react';

interface TipAttributes {
  tabIndex?: number;
  'data-tooltip'?: string;
  'aria-describedby'?: string;
}

/** useTip gives an element with a look of its own a note: spread props on it and put note inside it. It then takes keyboard focus, only so keyboard users see the note. With no text, both are empty. */
export function useTip(text: string | undefined): { props: TipAttributes; note: ReactNode } {
  const id = useId();
  if (text === undefined) return { props: {}, note: null };
  return { props: { tabIndex: 0, ...tipProps(id, text) }, note: <TipNote id={id} note={text} /> };
}

/** Tip shows plain text with a note, reachable by keyboard; with no note, just the text. */
export default function Tip({ note, children }: { note: string | undefined; children: ReactNode }) {
  const tip = useTip(note);
  if (note === undefined) return <>{children}</>;
  return (
    <span {...tip.props}>
      {children}
      {tip.note}
    </span>
  );
}

/**
 * ColumnNote is the ⓘ beside a column's name that opens the column's note on a tap, hover or keyboard focus; with
 * no note, nothing. label names the button for screen readers when what it follows is not a column.
 */
export function ColumnNote({ note, label = tr('About this column') }: { note: string | undefined; label?: string }) {
  const id = useId();
  if (note === undefined) return null;
  // The ⓘ is text after a no-break space, so it stays on the line of the name it follows; the button lies over it.
  return (
    <span className="col-note-slot">
      {'\u00A0'}
      <span aria-hidden="true">ⓘ</span>
      <button type="button" className="col-note" aria-label={label} {...tipProps(id, note)}>
        <TipNote id={id} note={note} />
      </button>
    </span>
  );
}

/** TipNote is a control's tooltip for screen readers, hidden on screen: the control points at id with aria-describedby. */
export function TipNote({ id, note }: { id: string; note: string | undefined }) {
  if (note === undefined) return null;
  return (
    <span id={id} hidden>
      {note}
    </span>
  );
}

/** tipProps are the attributes that give a focusable control its tooltip and point screen readers at its TipNote. */
export function tipProps(id: string, note: string | undefined): { 'data-tooltip'?: string; 'aria-describedby'?: string } {
  return note === undefined ? {} : { 'data-tooltip': note, 'aria-describedby': id };
}
