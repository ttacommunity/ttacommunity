/** Text with a note: the site's tooltip shows the note on hover and keyboard focus, and screen readers read it as the text's description. */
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
