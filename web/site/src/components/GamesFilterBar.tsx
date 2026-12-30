/** The filters above a games table: the page's own choices first, then a player and games with a replay code, where the page has them. */
import { tr } from '@ttac/shared/i18n';
import type { ReactNode } from 'react';
import PlayerPicker from './PlayerPicker';

type Standard = { players: string[]; player: string; onPlayer: (player: string) => void; coded: boolean; onCoded: (coded: boolean) => void };

/** GamesOnly is a box, for a games filter bar, that keeps only the games its label names. */
export function GamesOnly({ label, checked, onChange }: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="games-coded check-inline">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>{label}</span>
    </label>
  );
}

/** GamesFilterBar shows children (the page's own choices), a player picker over players and the replay-code box, reporting each change; a page with its own player filter gives neither. */
export default function GamesFilterBar({ children, ...standard }: { children?: ReactNode } & (Standard | { [K in keyof Standard]?: undefined })) {
  return (
    <div className="games-filters">
      {children}
      {standard.players !== undefined && (
        <>
          <PlayerPicker players={standard.players} value={standard.player} onPick={standard.onPlayer} />
          <GamesOnly label={tr('Only games with a replay code')} checked={standard.coded} onChange={standard.onCoded} />
        </>
      )}
    </div>
  );
}
