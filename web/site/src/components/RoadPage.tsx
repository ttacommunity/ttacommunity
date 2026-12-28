/** A player's road page: a tournament and season to pick from those they entered, and how they went and who they faced in it (?name=, ?t=, ?s=). */
import { tr } from '@ttac/shared/i18n';
import { catalogueGames, currentRun, player as fetchPlayer, playerResults, seasonBracket, type PlayerResult } from '@ttac/shared/ratings';
import { useState } from 'react';
import { achievementsHref } from '../lib/achievements';
import { bracketRounds, entrantNamed } from '../lib/bracket';
import { seasonName } from '../lib/catalogue-view';
import { allPages, roadGames, roadHref, roadShown, tournamentsEntered, type Entered } from '../lib/player-road';
import { matrixHref, playerHref } from '../lib/player-view';
import { editionName, peak, reached, reachedHref, resultText } from '../lib/results';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import PlayerHeader from './PlayerHeader';
import { LadderClimb, RoadGames } from './RoadGames';
import RoadSteps from './RoadSteps';
import SeasonPick from './SeasonPick';
import { useKeptLoad, useLoad } from './useLoad';
import ViewBar from './ViewBar';
import Waiting from './Waiting';

/** RoadPage shows a road of the player named in the address, the latest until another is picked. */
export default function RoadPage({ apiUrl }: { apiUrl: string }) {
  const [asked, setAsked] = useState(() => {
    const q = new URLSearchParams(window.location.search);
    return { name: q.get('name') ?? '', slug: q.get('t'), season: q.get('s') };
  });
  const state = useLoad('road', async () => {
    if (asked.name === '') throw new Error(tr('No player named in the address.'));
    const { run_id: run } = await currentRun(apiUrl);
    const [player, results] = await Promise.all([fetchPlayer(apiUrl, run, asked.name), playerResults(apiUrl, run, asked.name)]);
    document.title = tr('{name} - Tournament Road | Through the Ages', { name: player.name });
    return { run, player, results, entered: tournamentsEntered(results) };
  });
  if (state.kind !== 'ready') return <Waiting load={state} what="this player" />;
  const { run, player, results, entered } = state.data;
  const shown = roadShown(entered, asked.slug, asked.season);
  const inIt = results.filter((r) => r.slug === shown?.entered.slug && (shown.entered.ladder || r.season === shown.season));
  const more = inIt[0] === undefined ? null : reachedHref(inIt[0], player.name);
  const pick = (slug: string, season: string | null) => {
    const next = roadShown(entered, slug, season);
    if (next === null) return;
    setAsked({ ...asked, slug, season: next.season });
    window.history.replaceState(null, '', roadHref(player.name, { slug, season: next.season }));
  };
  return (
    <>
      <PlayerHeader
        player={player}
        back={{ href: playerHref(player.name), label: tr('Player Profile') }}
        page="road"
        hrefs={{ profile: playerHref(player.name), achievements: achievementsHref(player.name), road: roadHref(player.name), years: matrixHref(player.name) }}
      />
      {shown === null ? (
        <Message>{tr('{name} has not played in a tournament on this site.', { name: player.name })}</Message>
      ) : (
        <Panels>
          <ViewBar
            actions={
              more === null ? undefined : (
                <a href={more} className="btn-antique">
                  {inIt[0]?.bracket ? tr('See the bracket') : tr('Season table')} »
                </a>
              )
            }
          >
            <label>
              <span className="view-bar-label">{tr('Tournament:')}</span>
              <select className="input-antique" value={shown.entered.slug} onChange={(e) => pick(e.target.value, null)}>
                {entered.map((t) => (
                  <option key={t.slug} value={t.slug}>
                    {t.name}
                  </option>
                ))}
              </select>
            </label>
            {!shown.entered.ladder && <SeasonPick id="road-season" seasons={shown.entered.seasons} value={shown.season} word={shown.entered.word || 'Season'} onChange={(season) => pick(shown.entered.slug, season)} />}
          </ViewBar>
          {inIt[0]?.bracket ? (
            <BracketRoad apiUrl={apiUrl} run={run} entered={shown.entered} season={shown.season} player={player.name} />
          ) : (
            <GamesRoad apiUrl={apiUrl} run={run} entered={shown.entered} season={shown.season} player={player.name} results={inIt} />
          )}
        </Panels>
      )}
    </>
  );
}

type RoadProps = { apiUrl: string; run: number; entered: Entered; season: string; player: string };

/** titleOf names a season of a tournament, or a whole ladder. */
const titleOf = (t: Entered, season: string) => (t.ladder ? t.name : `${t.name} ${seasonName(season, t.word || undefined)}`);

/** BracketRoad is the player's road through a season shown as a bracket, round by round. */
function BracketRoad({ apiUrl, run, entered, season, player }: RoadProps) {
  const load = useKeptLoad(JSON.stringify([run, entered.slug, season]), () =>
    seasonBracket(apiUrl, run, entered.slug, season).then((b) => ({ title: titleOf(entered, season), rounds: bracketRounds(b), thirdPlace: b.third_place ?? null })),
  );
  if (load.kind !== 'ready') return <Waiting load={load} what="the bracket" />;
  const { title, rounds, thirdPlace } = load.data;
  const entrant = entrantNamed(rounds, player);
  return (
    <Panel id="road" title={title}>
      {entrant === null ? <Message form="inline">{tr('{name} is not in this bracket.', { name: player })}</Message> : <RoadSteps rounds={rounds} thirdPlace={thirdPlace} entrant={entrant} />}
    </Panel>
  );
}

/** outcome sums up how the player did: their best in a ladder, else how far they got and their result. */
function outcome(ladder: boolean, results: readonly PlayerResult[]): string {
  const best = peak(results);
  if (ladder) return best === null ? '' : tr('Best: {placement} ({season})', { placement: reached(best), season: editionName(best) });
  return results.map((r) => [reached(r), resultText(r)].filter((x) => x !== '—').join(' · ')).join(', ');
}

/** GamesRoad is the player's games in a season, or in every season of a ladder, in the order played. */
function GamesRoad({ apiUrl, run, entered, season, player, results }: RoadProps & { results: readonly PlayerResult[] }) {
  const { slug, ladder } = entered;
  const load = useKeptLoad(JSON.stringify([run, slug, ladder || season, player]), () =>
    allPages((page) => catalogueGames(apiUrl, run, slug, { season: ladder ? undefined : season, player, page })).then((games) => ({
      title: titleOf(entered, season),
      ladder,
      outcome: outcome(ladder, results),
      slug,
      games: roadGames(games, player, results),
    })),
  );
  if (load.kind !== 'ready') return <Waiting load={load} what="the games" />;
  const d = load.data;
  return (
    <Panel
      id="road"
      title={d.title}
      subtitle={d.ladder ? tr('Their first game is on the left and their latest on the right. The higher a game is drawn, the higher its rung.') : undefined}
      aside={d.outcome !== '' && <span className="tag">{d.outcome}</span>}
    >
      {d.games.length === 0 ? <Message form="inline">{tr('No games to show.')}</Message> : d.ladder ? <LadderClimb slug={d.slug} games={d.games} /> : <RoadGames slug={d.slug} games={d.games} />}
    </Panel>
  );
}
