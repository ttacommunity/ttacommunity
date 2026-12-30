/** The Pulse games page: every finished Pulse game, newest first, narrowed by season, mode, player and whether it has a video; a link can open it at one game. */
import { tr } from '@ttac/shared/i18n';
import NewerOlder from '@ttac/shared/NewerOlder';
import { count } from '@ttac/shared/numbers';
import PageHeader from '@ttac/shared/PageHeader';
import { browserStorage } from '@ttac/shared/storage';
import { viewerZone } from '@ttac/shared/time';
import { useEffect, useMemo, useState } from 'react';
import { seemsSignedIn, sharedMe } from '../lib/account';
import { GAMES_PER_PAGE } from '../lib/games-table';
import { fetchPulseMatchesQuery, fetchPulseSeasonList, pulseMatchesQueryParams, type PulseMatchMode } from '../lib/pulse';
import { linkedPulseGame, pulseGameRow } from '../lib/pulse-games';
import GamesFilterBar, { GamesOnly } from './GamesFilterBar';
import GamesTable from './GamesTable';
import Panel from './Panel';
import Panels from './Panels';
import PulsePlayerFilter, { usePulsePlayerFilter } from './PulsePlayerFilter';
import { SpoilerButton } from './Spoilers';
import { useLoad } from './useLoad';
import { useSpoilers } from './useSpoilers';
import Waiting from './Waiting';

const MODES: readonly PulseMatchMode[] = ['1v1', '3p', '4p', '2v2'];

export default function PulseGamesPage({ apiUrl }: { apiUrl: string }) {
  const zone = viewerZone();
  const shown = useSpoilers();
  const [season, setSeason] = useState('');
  const [mode, setMode] = useState<PulseMatchMode | 'all'>('all');
  const [withVideo, setWithVideo] = useState(false);
  const [linked] = useState(() => linkedPulseGame(window.location.search));
  /** The page asked for: a number, or the one holding the linked game until a filter or page is chosen. */
  const [at, setAt] = useState<{ page: number; game: number | null }>({ page: 1, game: linked });
  const setPage = (page: number) => setAt({ page, game: null });
  const [me, setMe] = useState<string | null>(null);

  useEffect(() => {
    if (!seemsSignedIn(browserStorage())) return;
    sharedMe(apiUrl)
      .then((who) => setMe(who?.member ? who.member.player || who.member.name : null))
      .catch(() => undefined);
  }, [apiUrl]);

  const list = useLoad('seasons', () => fetchPulseSeasonList(apiUrl));
  const seasons = list.kind === 'ready' ? list.data.seasons : [];
  const names = useMemo(() => (list.kind === 'ready' ? (list.data.players ?? []) : []), [list]);
  const players = useMemo(() => names.map((name) => ({ name })), [names]);
  const { filter, box } = usePulsePlayerFilter(names, me, () => setPage(1));

  const query = pulseMatchesQueryParams({ season, mode, state: 'finished', withVideo, ...filter, ...at, limit: GAMES_PER_PAGE });
  const load = useLoad(query, () => fetchPulseMatchesQuery(apiUrl, query, at.page));
  const data = load.kind === 'ready' && list.kind !== 'loading' ? load.data : null;
  const reached = data !== null && at.game !== null;
  useEffect(() => {
    if (reached) document.getElementById('chosen-game')?.scrollIntoView({ block: 'center' });
  }, [reached]);
  const waitingFor = load.kind === 'ready' ? ({ kind: 'loading' } as const) : load;

  return (
    <>
      <PageHeader icon="🎮" title={tr('TTA Pulse: Games')} subtitle={tr('Every finished Pulse game, newest first, with its replay code.')} />
      <Panels>
        <Panel
          id="games"
          title={tr('Games')}
          subtitle={tr('Dates are on your clocks ({zone}). Click a code to copy it.', { zone })}
          aside={
            <>
              {data !== null && <span className="tag">{data.total === 1 ? tr('{count} game', { count: count(data.total) }) : tr('{count} games', { count: count(data.total) })}</span>}
              <SpoilerButton />
            </>
          }
        >
          <GamesFilterBar>
            <label>
              <span>{tr('Season')}</span>
              <select
                className="input-antique"
                id="games-season"
                value={season}
                onChange={(e) => {
                  setSeason(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">{tr('All seasons')}</option>
                {seasons.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              <span>{tr('Mode')}</span>
              <select
                className="input-antique"
                id="games-mode"
                value={mode}
                onChange={(e) => {
                  setMode(e.target.value as PulseMatchMode | 'all');
                  setPage(1);
                }}
              >
                <option value="all">{tr('All modes')}</option>
                {MODES.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </label>
            <PulsePlayerFilter players={players} {...box} />
            <GamesOnly
              label={tr('Only games with a video')}
              checked={withVideo}
              onChange={(checked) => {
                setWithVideo(checked);
                setPage(1);
              }}
            />
          </GamesFilterBar>
          <GamesTable
            caption={tr('The games these filters keep, newest first')}
            context={tr('Season')}
            rows={data?.matches.map((m) => pulseGameRow(m, seasons, zone, shown, linked)) ?? []}
            waiting={data === null ? <Waiting load={waitingFor} what="the games" form="row" colSpan={5} /> : undefined}
            empty={tr('No games match these filters.')}
          />
          {data !== null && <NewerOlder page={data.page} pages={data.pages} onPage={setPage} />}
        </Panel>
      </Panels>
    </>
  );
}
