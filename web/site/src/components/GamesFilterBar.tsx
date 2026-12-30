/** The filters above a games table: the page's own choices first, then a player and games with a replay code, where the page has them. */
import { tr } from '@ttac/shared/i18n';
import type { ReactNode } from 'react';
import PlayerPicker from './PlayerPicker';

type Standard = { players: string[]; player: string; onPlayer: (player: string) => void; coded: boolean; onCoded: (coded: boolean) => void };

/** GamesFilterBar shows children (the page's own choices), a player picker over players and the replay-code box, reporting each change; a page with its own player filter gives neither. */
export default function GamesFilterBar({ children, ...standard }: { children?: ReactNode } & (Standard | { [K in keyof Standard]?: undefined })) {
  return (
    <div className="games-filters">
      {children}
      {standard.players !== undefined && (
        <>
          <PlayerPicker players={standard.players} value={standard.player} onPick={standard.onPlayer} />
          <label className="games-coded check-inline">
            <input type="checkbox" checked={standard.coded} onChange={(e) => standard.onCoded(e.target.checked)} />
            <span>{tr('Only games with a replay code')}</span>
          </label>
        </>
      )}
    </div>
  );
}
