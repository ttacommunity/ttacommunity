/** The players chosen, each a chip that removes them. */
import Chip from '@ttac/shared/Chip';
import { tr } from '@ttac/shared/i18n';

export default function PlayerChips({ players, onChange }: { players: readonly string[]; onChange: (players: string[]) => void }) {
  return players.map((name) => (
    <Chip key={name} removeLabel={tr('Remove {name}', { name })} onRemove={() => onChange(players.filter((p) => p !== name))}>
      👤 {name}
    </Chip>
  ));
}
