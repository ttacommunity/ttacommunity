/** A phrase with links, bold text or figures inside it, in the page's language. */
import { Fragment, type ReactNode } from 'react';
import { pieces, tr, type Piece } from './i18n';

interface Props {
  /** The phrase in English, with <1>…</1> around the words parts[0] draws, <2>…</2> around parts[1]'s, and {names} for values. */
  text: string;
  /** What draws each mark, given the words inside it. */
  parts?: readonly ((words: ReactNode) => ReactNode)[];
  values?: Readonly<Record<string, ReactNode>>;
}

/** Rich draws a phrase already in the reader's language; an Astro file uses it with its own translator. */
export function Rich({ text, parts = [], values = {} }: Props) {
  const draw = (all: Piece[]): ReactNode =>
    all.map((p, i) => {
      if (typeof p === 'string') return p;
      if ('value' in p) return <Fragment key={i}>{values[p.value] ?? `{${p.value}}`}</Fragment>;
      const words = draw(p.inside);
      return <Fragment key={i}>{parts[p.mark - 1]?.(words) ?? words}</Fragment>;
    });
  return <>{draw(pieces(text))}</>;
}

/** Tr draws a phrase in the page's language. */
export default function Tr({ text, ...rest }: Props) {
  return <Rich text={tr(text)} {...rest} />;
}
