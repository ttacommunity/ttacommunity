/** The chips of a tournament played for them: who is playing and who is out, what is in hand, and the columns of its tables. */
import { tr } from '@ttac/shared/i18n';
import { currentRun, RatingsApiError, seasonChips, type ChipPlayer, type ChipStage, type CurrentTournamentPlayer, type SeasonChips } from '@ttac/shared/ratings';
import type { SortColumns } from '@ttac/shared/sort';
import { PLAYER_COLUMNS } from './current-tournaments';
import { fetchFor, myFeatures } from './features';

/** CHIPS is the key admin shows or hides the chips by. */
const CHIPS = 'poker-cup-chips';

/** loadChips asks for a season's chips; null when this visitor does not see them, or the api no longer shows them. */
export async function loadChips(apiUrl: string, slug: string, season: string): Promise<SeasonChips | null> {
  const audience = (await myFeatures(apiUrl)).get(CHIPS);
  if (audience === undefined) return null;
  const run = await currentRun(apiUrl);
  return seasonChips(apiUrl, run.run_id, slug, season, fetchFor(audience)).catch((e: unknown) => {
    if (e instanceof RatingsApiError && e.status === 404) return null;
    throw e;
  });
}

/** CountedPlayer is a player of a current tournament with their chips; null where none are counted. */
export type CountedPlayer = CurrentTournamentPlayer & { counted: ChipPlayer | null };

/** withChips splits a tournament's players, at CGE's stage of that number, into those playing and those out, the last to go out first. Who timed out is out at once; who is out of a stage but joined a later one was brought back. */
export function withChips(players: readonly CurrentTournamentPlayer[], chips: SeasonChips, stage: number | null): { playing: CountedPlayer[]; out: CountedPlayer[] } {
  const byName = new Map(chips.players.map((p) => [p.name, p]));
  const label = (n: number) => chips.stages.find((s) => s.number === n)?.label ?? null;
  const joined = players
    .filter((p) => !p.waiting && p.eliminated_in === null)
    .map((p) => ({ ...p, counted: p.known ? (byName.get(p.name) ?? null) : null }));
  const playing = joined.filter((p) => p.counted === null || p.counted.out === null || (stage ?? 0) > p.counted.stage);
  const still = new Set(playing.filter((p) => p.known).map((p) => p.name));
  const out = chips.players
    .filter((p) => p.out !== null && !still.has(p.name))
    .map((p) => ({ name: p.name, known: true, waiting: false, eliminated_in: label(p.stage), list: p.list, counted: p }));
  return { playing, out };
}

/** inHand is the chips a player has not staked on a game still going; null without one. */
export function inHand(p: ChipPlayer): number | null {
  return p.chips === null || p.in_play === null ? null : p.chips - p.in_play;
}

/** cashbackDue is the cashback a player is still to be paid; null for one who is out, as only those still in are paid it. */
export function cashbackDue(p: ChipPlayer): number | null {
  return p.out === null ? p.cashback : null;
}

/** outText says why a player is out. */
export function outText(out: NonNullable<ChipPlayer['out']>): string {
  return { timed_out: tr('Timed out'), too_few_chips: tr('Too few chips'), not_seated: tr('Not seated') }[out];
}

/** stillIn is how many players are not out. */
export function stillIn(chips: SeasonChips): number {
  return chips.players.filter((p) => p.out === null).length;
}

/** earlierStages is the stages a table of the chips has a column for: all but the latest, whose chips the players have now. */
export function earlierStages(chips: SeasonChips): ChipStage[] {
  return chips.stages.slice(0, -1);
}

/** COUNTED_COLUMNS are what a current tournament's players with chips sort by. */
export const COUNTED_COLUMNS: SortColumns<CountedPlayer, 'chips' | 'in_play' | 'cashback' | keyof typeof PLAYER_COLUMNS> = {
  ...PLAYER_COLUMNS,
  chips: { value: (p) => p.counted?.chips ?? null, first: 'desc' },
  in_play: { value: (p) => p.counted?.in_play ?? null, first: 'desc' },
  cashback: { value: (p) => (p.counted === null ? null : cashbackDue(p.counted)), first: 'desc' },
};

/** CHIP_COLUMNS are what a season's chips sort by, until which they are by place. */
export const CHIP_COLUMNS: SortColumns<ChipPlayer, 'player' | 'chips' | 'in_play' | 'cashback'> = {
  player: { value: (p) => p.name.toLowerCase(), first: 'asc' },
  chips: { value: (p) => p.chips, first: 'desc' },
  in_play: { value: (p) => p.in_play, first: 'desc' },
  cashback: { value: cashbackDue, first: 'desc' },
};
