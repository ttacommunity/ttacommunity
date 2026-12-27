/** CopyButton copies text to the clipboard, saying on the button for a moment how it went. */
import { useCopy } from '@ttac/shared/copy';

interface Props {
  /** The button's words, such as "Copy seeding". */
  label: string;
  text: string;
  /** What it copies, such as "group 3", for one of many in a table's rows. */
  row?: string;
}

export default function CopyButton({ label, text, row }: Props) {
  const { copied, copy } = useCopy();
  const said = copied === null ? '' : copied ? 'Copied' : 'Could not copy';
  return (
    <>
      <button type="button" className={row === undefined ? 'btn-antique' : 'btn-antique btn-compact'} aria-label={row === undefined ? undefined : `${label} ${row}`} onClick={() => copy(text)}>
        {said === '' ? label : said}
      </button>
      <span className="visually-hidden" role="status">
        {said}
      </span>
    </>
  );
}
