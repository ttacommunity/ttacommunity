/** A game's state on a panel's right: a pill, its Age once one is known, and its code to copy. */
import CopyCode from '@ttac/shared/CopyCode';
import './GameStateAside.css';

type Props = { state: string; age?: string | null; code?: string | null };

/** GameStateAside shows state, and age and code when given. */
export default function GameStateAside({ state, age = null, code = null }: Props) {
  return (
    <div className="game-state-aside">
      <span className="pill">{state}</span>
      {age !== null && age !== '' && <span className="tag">{age}</span>}
      {code !== null && code !== '' && <CopyCode code={code} />}
    </div>
  );
}
