/** A stepladder's opponent choice: what the choosing player may do, and a button for each player they may meet, the one chosen pressed. */
import { seededName } from '@ttac/shared/blitz';
import { tr } from '@ttac/shared/i18n';
import { choiceText, type OpponentChoice } from '../lib/your-blitz';
import './ChooseOpponent.css';

type Props = { choice: OpponentChoice; busy: boolean; /** Called with the entrant chosen. */ onChoose: (entrant: number) => void };

/** ChooseOpponent shows a choice of opponent and calls onChoose with the one pressed. */
export default function ChooseOpponent({ choice, busy, onChoose }: Props) {
  return (
    <div className="choose-opponent" role="group" aria-label={tr('Choose your opponent')}>
      <p>{choiceText(choice)}</p>
      <div className="choose-opponent-buttons">
        {choice.options.map((o) => (
          <button key={o.entrant} type="button" className="btn-antique" aria-pressed={o.entrant === choice.chosen} disabled={busy} onClick={() => onChoose(o.entrant)}>
            {seededName(o.name, o.seed)}
          </button>
        ))}
      </div>
    </div>
  );
}
