/** An action's outcome: its word and text on a dark panel edged green when done, red when not, with a close button when onClose is given. Spans throughout, so it fits inside a paragraph too. */
import { tr } from './i18n';
import { useEffect, useRef, type ReactNode } from 'react';
import { noticeHeading, type OutcomeKind } from './outcome';

/** OutcomeNotice shows kind's word and text, scrolled into view when scroll is set. An action's outcome takes onClose; a load that failed stays, as it stays true until a reload. */
export default function OutcomeNotice({ kind, text, onClose, scroll = true }: { kind: OutcomeKind; text: ReactNode; onClose?: () => void; scroll?: boolean }) {
  const box = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (scroll) box.current?.scrollIntoView({ block: 'nearest' });
  }, [kind, text, scroll]);
  return (
    <span ref={box} className={`notice notice-${kind}`}>
      <span className="notice-body">
        <strong className="notice-heading">{noticeHeading(kind)}</strong>
        <span className="notice-text">{text}</span>
      </span>
      {onClose !== undefined && (
        <button type="button" className="btn-icon btn-compact" aria-label={tr('Close')} onClick={onClose}>
          ×
        </button>
      )}
    </span>
  );
}
