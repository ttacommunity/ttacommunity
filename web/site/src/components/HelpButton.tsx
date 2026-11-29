/** An ⓘ beside a control that opens a sheet saying what the control does: tapped on a phone as well as clicked. */
import { useRef, useState, type ReactNode } from 'react';
import Sheet from '@ttac/shared/Sheet';

interface Props {
  /** What the ⓘ explains, for screen readers and the hover: "What the search finds". */
  label: string;
  /** The sheet's heading. */
  title: string;
  /** Names the sheet's heading for screen readers; unique on the page. */
  id: string;
  children: ReactNode;
}

/** HelpButton shows the ⓘ, and the sheet while it is open. */
export default function HelpButton({ label, title, id, children }: Props) {
  const [opener, setOpener] = useState<HTMLElement | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <>
      <button type="button" className="btn-icon" title={label} aria-label={label} onClick={(e) => setOpener(e.currentTarget)}>
        ⓘ
      </button>
      {opener !== null && (
        <Sheet dialog={dialog} id={id} title={title} opener={opener} onClose={() => setOpener(null)}>
          <div className="sheet-body">{children}</div>
        </Sheet>
      )}
    </>
  );
}
