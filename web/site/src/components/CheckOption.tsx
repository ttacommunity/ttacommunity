/** A setting to tick, with its explanation in sight below it rather than in a tooltip. */
import type { ReactNode } from 'react';
import './CheckOption.css';

interface Props {
  label: string;
  /** What ticking it does, when the label alone does not say. */
  help?: ReactNode;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}

export default function CheckOption({ label, help, checked, disabled, onChange }: Props) {
  return (
    <span className="check-option">
      <label>
        <input type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
        <span>{label}</span>
      </label>
      {help !== undefined && <span className="check-option-help">{help}</span>}
    </span>
  );
}
