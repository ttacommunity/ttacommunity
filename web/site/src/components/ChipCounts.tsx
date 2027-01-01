/** The chips of a tournament's season played for them, every player's with what they have in play and had after each stage; nothing for a visitor who does not see them. */
import { useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import type { ChipPlayer, SeasonChips } from '@ttac/shared/ratings';
import SortHeader, { alignClass, useSort } from '@ttac/shared/SortHeader';
import { CHIP_COLUMNS, earlierStages, loadChips, outText, stillIn } from '../lib/chips';
import { InPlayCell, ChipsCell } from './ChipCells';
import FindMe, { useMyPlayer, useOwnRow } from './FindMe';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import SeasonPick from './SeasonPick';
import { useLoad } from './useLoad';
import { usePaged } from './usePaged';
import Waiting from './Waiting';

interface Props {
  apiUrl: string;
  slug: string;
  /** The seasons played for chips, oldest first. */
  seasons: readonly { label: string }[];
  /** The tournament's word for a season. */
  word: string;
}

/** ChipCounts loads the latest season's chips, or those of the one chosen. */
export default function ChipCounts({ apiUrl, slug, seasons, word }: Props) {
  const [season, setSeason] = useState(seasons[seasons.length - 1]?.label ?? '');
  const load = useLoad(`${slug}/${season}`, () => loadChips(apiUrl, slug, season));
  if (load.kind === 'loading' || (load.kind === 'ready' && load.data === null)) return null;
  return (
    <Panel id="chips" title={tr('Chip counts')} aside={<SeasonPick id="chips-season" seasons={seasons} value={season} word={word} onChange={setSeason} />}>
      {load.kind === 'ready' && load.data !== null ? <Counts key={season} apiUrl={apiUrl} chips={load.data} /> : <Waiting load={load} what="the chips" />}
    </Panel>
  );
}

/** Counts is the table, by place until a column is chosen; the reader's own row is marked once they ask for it. */
function Counts({ apiUrl, chips }: { apiUrl: string; chips: SeasonChips }) {
  const [rows, sort, onSort] = useSort(chips.players, CHIP_COLUMNS);
  const [page, pager, goTo] = usePaged(rows, `${sort?.col}-${sort?.desc}`, 'players');
  const me = useMyPlayer(apiUrl);
  const { row, find } = useOwnRow();
  const [asked, setAsked] = useState(false);
  const mine = rows.findIndex((p) => p.name === me);
  const findMe = () => {
    setAsked(true);
    if (mine < 0) return;
    goTo(mine);
    find();
  };
  const stages = earlierStages(chips);
  const at = (number: number) => chips.stages.findIndex((s) => s.number === number);
  return (
    <>
      <p className="records-intro">
        {tr("Worked out every night from the games finished by then, by the tournament's rules. {still} of {players} players are still in.", { still: count(stillIn(chips)), players: count(chips.players.length) })}{' '}
        {tr('A player who resigns wins no chips, whatever their place.')}
      </p>
      <FindMe player={me} onFind={findMe} note={asked && mine < 0 ? tr('You are not in this tournament.') : undefined} />
      <ScrollTable label={tr('Chip counts')}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('Chip counts')}</caption>
          <thead>
            <tr>
              <th scope="col" className={alignClass('end')}>#</th>
              <SortHeader col="chips" sort={sort} onSort={onSort} align="end">{tr('Chips')}</SortHeader>
              <SortHeader col="player" sort={sort} onSort={onSort}>{tr('Player')}</SortHeader>
              <SortHeader col="in_play" sort={sort} onSort={onSort} align="end" hint={tr('What a player whose game is still going paid to play it, and the pot the table plays for.')}>{tr('In play')}</SortHeader>
              <SortHeader col="cashback" sort={sort} onSort={onSort} align="end" hint={tr('Earned in the games so far and not paid out yet. It joins the chips when the tournament pays it.')}>{tr('Cashback')}</SortHeader>
              {stages.map((s) => (
                <th key={s.number} scope="col" className={alignClass('end')}>{tr('After {stage}', { stage: s.label })}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {page.map((p) => (
              <tr key={p.name} ref={p.name === me ? row : undefined} className={p.name === me ? 'row-chosen' : undefined}>
                <td className={alignClass('end')}>{p.place === null ? '—' : count(p.place)}</td>
                <ChipsCell p={p} />
                <td>
                  <PlayerLink name={p.name} />
                  {p.out !== null && <div className="muted chip-cell-sub">{outLine(p.out, chips.stages[at(p.stage)]?.label ?? '')}</div>}
                </td>
                <InPlayCell p={p} />
                <td className={alignClass('end')}>{p.cashback.toFixed(2)}</td>
                {stages.map((s) => {
                  const after = p.chips_after[at(s.number)] ?? null;
                  return <td key={s.number} className={alignClass('end')}>{after === null ? '—' : count(after)}</td>;
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      {pager}
    </>
  );
}

/** outLine says where and why a player went out. */
function outLine(out: NonNullable<ChipPlayer['out']>, stage: string): string {
  return tr('Out in {stage}: {reason}', { stage, reason: outText(out) });
}
