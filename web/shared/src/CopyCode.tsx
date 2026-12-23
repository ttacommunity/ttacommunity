/** Text a reader may want to paste elsewhere, such as a game's replay code, with a button that copies it; a dash when there is none. */
import { tr } from './i18n';
import { useCopy } from './copy';

/** CopyCode shows code and copies it on a click: the button ticks once copied, and where the browser refuses, a note asks to select it. what names it for the button's label. */
export default function CopyCode({ code, what = 'replay code' }: { code: string | null; what?: string }) {
  const { copied, copy } = useCopy();
  if (code === null) return <span className="copy-code-none">—</span>;
  return (
    <div className="copy-code">
      <code>{code}</code>
      <button type="button" className="btn-icon btn-compact" onClick={() => copy(code)} title={tr(`Copy ${what}`)} aria-label={tr(`Copy the ${what} {code}`, { code })}>
        {copied === true ? '✓' : '📋'}
      </button>
      <span className="copy-code-note" aria-live="polite">
        {copied === null ? '' : copied ? <span className="visually-hidden">{tr('Copied')}</span> : tr('Select to copy')}
      </span>
    </div>
  );
}
