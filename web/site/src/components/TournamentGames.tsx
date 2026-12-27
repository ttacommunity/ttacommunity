/** A tournament's games, newest first, narrowed by season, stage and group, with one-click replay codes. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useRef, useState } from 'react';
import { catalogueGames, type CatalogueSeason, type GamesFilter } from '@ttac/shared/ratings';
import { catalogueGameRow, linkedGames, seasonName, stageName } from '../lib/catalogue-view';
import { gamesTag } from '../lib/games-table';
import GamesTable from './GamesTable';
import NewerOlder from '@ttac/shared/NewerOlder';
import GamesFilterBar from './GamesFilterBar';
import Waiting from './Waiting';
import { useLoad } from './useLoad';
import Panel from './Panel';

/** TournamentGames lists one tournament's games for a run, with filters that follow its seasons and stages; pick chooses a season from outside. */
export default function TournamentGames({
  apiUrl,
  run,
  slug,
  seasons,
  players,
  pick,
  seasonWord,
  stageWord,
}: {
  apiUrl: string;
  run: number;
  slug: string;
  seasons: CatalogueSeason[];
  players: string[];
  pick: { season: string; n: number };
  /** What the tournament calls a season and a stage. */
  seasonWord: string;
  stageWord: string;
}) {
  const [linked] = useState(() => linkedGames(new URLSearchParams(window.location.search)));
  const [filter, setFilter] = useState<GamesFilter>(linked.filter);
  const panel = useRef<HTMLElement>(null);
  /** The pick last scrolled to, once its games showed. */
  const scrolledTo = useRef(0);
  useEffect(() => {
    if (pick.n === 0) return;
    setFilter({ season: pick.season, page: 1 });
  }, [pick]);
  const load = useLoad(JSON.stringify([run, slug, filter]), () => catalogueGames(apiUrl, run, slug, filter));

  const season = seasons.find((s) => s.label === filter.season);
  const stages = season !== undefined && (season.stages.length > 1 || season.stages[0]?.label !== '') ? season.stages : [];
  const data = load.kind === 'ready' ? load.data : null;
  const narrow = (next: Partial<GamesFilter>) => setFilter((f) => ({ ...f, ...next, page: next.page ?? 1, game: undefined }));
  const showing = data !== null && pick.n > 0 && filter.season === pick.season;
  useEffect(() => {
    if (!showing || scrolledTo.current === pick.n) return;
    scrolledTo.current = pick.n;
    panel.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }, [showing, pick]);
  const reached = data !== null && filter.game !== undefined;
  useEffect(() => {
    if (reached) document.getElementById('chosen-game')?.scrollIntoView({ block: 'center' });
  }, [reached]);

  return (
    <Panel id="games" title={tr('Games')} ref={panel} aside={data !== null && <span className="tag">{gamesTag(data.total, data.coded, filter.coded === true)}</span>}>
      <GamesFilterBar players={players} player={filter.player ?? ''} onPlayer={(player) => narrow({ player })} coded={filter.coded === true} onCoded={(coded) => narrow({ coded })}>
        <label>
          <span>{tr(seasonWord)}</span>
          <select className="input-antique" id="games-season" value={filter.season ?? ''} onChange={(e) => narrow({ season: e.target.value, stage: '', group: '' })}>
            <option value="">{tr(`Every ${seasonWord.toLowerCase()}`)}</option>
            {seasons.map((s) => (
              <option key={s.label} value={s.label}>
                {seasonName(s.label, seasonWord)}
              </option>
            ))}
          </select>
        </label>
        {stages.length > 0 && (
          <label>
            <span>{tr(stageWord)}</span>
            <select className="input-antique" id="games-stage" value={filter.stage ?? ''} onChange={(e) => narrow({ stage: e.target.value, group: '' })}>
              <option value="">{tr(`Every ${stageWord.toLowerCase()}`)}</option>
              {stages.map((st) => (
                <option key={st.label} value={st.label}>
                  {stageName(st.label)}
                </option>
              ))}
            </select>
          </label>
        )}
        {data !== null && data.groups.length > 0 && (
          <label>
            <span>{tr('Group')}</span>
            <select className="input-antique" id="games-group" value={filter.group ?? ''} onChange={(e) => narrow({ group: e.target.value })}>
              <option value="">{tr('All groups')}</option>
              {data.groups.map((g) => (
                <option key={g} value={g}>
                  {g}
                </option>
              ))}
            </select>
          </label>
        )}
      </GamesFilterBar>
      <p className="records-intro">
        {tr("Replay codes come from CGE's tournament pages, so not every game has one: older games and those we have not matched to CGE yet show none. Click a code to copy it.")}
      </p>
      <GamesTable
        caption={tr('The games these filters keep, newest first')}
        context={tr(seasonWord)}
        rows={data?.games.map((g) => catalogueGameRow(g, seasonWord, linked.game)) ?? []}
        waiting={data === null ? <Waiting load={load} what="the games" form="row" colSpan={5} /> : undefined}
        empty={tr('No games match these filters.')}
      />
      {data !== null && <NewerOlder page={data.page} pages={data.pages} onPage={(page) => narrow({ page })} />}
    </Panel>
  );
}
