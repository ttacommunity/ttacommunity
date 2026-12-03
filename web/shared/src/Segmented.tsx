/** A row of buttons choosing one value, in one of the site's three looks: a choice, tabs or a filter. */
import { useId, type ReactNode } from 'react';
import { TipNote, tipProps } from './Tip';
import { buttonClass, groupClass, type Look } from './segmented-look';

export interface Option<T> {
  value: T;
  label: ReactNode;
  /** A shorter label, shown in its place on a phone. */
  short?: string;
  /** Shown on hover and keyboard focus through the site's tooltip, and read by screen readers. */
  tooltip?: string;
  title?: string;
}

export type { Look };

interface Props<T> {
  label: string;
  options: Option<T>[];
  value: T;
  look?: Look;
  /** One option on each line, for a narrow column such as the options drawer. */
  stacked?: boolean;
  /** On a phone, the options share the bar's width equally, two to a row, under the prefix. */
  fill?: boolean;
  /** Shown before the buttons, such as "Format:". */
  prefix?: ReactNode;
  /** Each option as a link (a page address), or else as a button calling onChange. */
  link?: (value: T) => { href: string; onClick?: (e: React.MouseEvent<HTMLAnchorElement>) => void };
  onChange?: (value: T) => void;
}

/** Segmented shows each option as a button or link, with the chosen one pressed. */
export default function Segmented<T extends string | number>({ label, options, value, look = 'choice', stacked = false, fill = false, prefix, link, onChange }: Props<T>) {
  const id = useId();
  return (
    <div role="group" aria-label={label} className={groupClass(look, stacked, fill)}>
      {prefix}
      {options.map((o, i) => {
        const tipId = `${id}-${i}`;
        const note = <TipNote id={tipId} note={o.tooltip} />;
        const chosen = o.value === value;
        const className = buttonClass(look, chosen);
        const label =
          o.short === undefined ? (
            o.label
          ) : (
            <>
              <span className="label-full">{o.label}</span>
              <span className="label-short">{o.short}</span>
            </>
          );
        return link !== undefined ? (
          <a key={o.value} {...link(o.value)} className={className} aria-current={chosen ? 'true' : undefined} {...tipProps(tipId, o.tooltip)} title={o.title}>
            {label}
            {note}
          </a>
        ) : (
          <button
            key={o.value}
            type="button"
            className={className}
            aria-pressed={chosen}
            {...tipProps(tipId, o.tooltip)}
            title={o.title}
            onClick={() => onChange?.(o.value)}
          >
            {label}
            {note}
          </button>
        );
      })}
    </div>
  );
}
