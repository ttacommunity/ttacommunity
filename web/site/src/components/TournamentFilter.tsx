/** Narrowing results to tournaments: the drop-down that adds one, and the chips of those chosen. */
import Chip from '@ttac/shared/Chip';
import { tr } from '@ttac/shared/i18n';
import type { PlayerResult } from '@ttac/shared/ratings';
import { isOf, tournamentsPlayed, withName } from '../lib/results';

interface Props {
  chosen: readonly string[];
  onChange: (chosen: string[]) => void;
}

/** inTournaments keeps the results in the tournaments chosen, or all with none. */
export function inTournaments(results: readonly PlayerResult[], chosen: readonly string[]): readonly PlayerResult[] {
  return chosen.length === 0 ? results : results.filter((r) => chosen.some((t) => isOf(r, t)));
}

/** TournamentPick offers the tournaments in results that are not chosen yet. */
export function TournamentPick({ results, chosen, onChange }: Props & { results: readonly PlayerResult[] }) {
  const offered = tournamentsPlayed(results).filter((name) => !chosen.some((t) => t.toLowerCase() === name.toLowerCase()));
  return (
    <label>
      <span className="view-bar-label">{tr('Tournament:')}</span>
      <select className="input-antique" value="" onChange={(e) => onChange(withName(chosen, e.target.value))}>
        <option value="">{chosen.length === 0 ? tr('All Tournaments') : tr('Add a tournament')}</option>
        {offered.map((name) => (
          <option key={name} value={name}>
            {name}
          </option>
        ))}
      </select>
    </label>
  );
}

/** TournamentChips are the tournaments chosen, each removable. */
export function TournamentChips({ chosen, onChange }: Props) {
  return chosen.map((name) => (
    <Chip key={name} removeLabel={tr('Remove {name}', { name })} onRemove={() => onChange(chosen.filter((t) => t !== name))}>
      🏆 {name}
    </Chip>
  ));
}
