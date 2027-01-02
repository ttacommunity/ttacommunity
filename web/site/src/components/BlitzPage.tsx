/** The Blitz section: every blitz edition, or one edition (?t=&e=) with its sign-up box while it takes entries, the signed-in player's own game, its knockout and champion, then tabs for its standings, its Swiss games (the games list's table) and the entrants still in. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { blitzEdition, blitzEditions, revalidating, type BlitzEdition, type BlitzEditions } from '@ttac/shared/ratings';
import { viewerZone } from '@ttac/shared/time';
import type { components } from '@ttac/shared/api';
import { EDITION_COLUMNS, ENTRANT_COLUMNS, TIE_BREAKS, UNPLAYED_NOTE, editionHref, editionParams, formatLabel, lastTieBreak, reachedLabel, roundLine, scoringLine, seededName, startLabel, zoneLabel } from '@ttac/shared/blitz';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { nextSort, type Sort } from '@ttac/shared/sort';
import Sheet from '@ttac/shared/Sheet';
import type { Opener } from '@ttac/shared/modal';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { hashTab } from '@ttac/shared/tabs';
import { BLITZ_GAME_COLUMNS, asksToSignIn, blitzGames, knockoutRule, editionViews, notPlaying, openingView, placeLabel, placingNote, standingsTitle, pairingNotes, ratingText, resultsUpdated, roundOptions, splitRounds, type BlitzGamesFilter, type EditionView } from '../lib/blitz';
import YourBlitzGame from './YourBlitzGame';
import { yourRow, type MyBlitz } from '../lib/your-blitz';
import { TTA_DISCORD } from '../lib/links';
import SignInNote from './SignInNote';
import SignUpBox from './SignUpBox';
import BlitzAlertsSheet from './BlitzAlertsSheet';
import type { YourRow } from '../lib/blitz';
import { gamesTag, type GamesColumn } from '../lib/games-table';
import GamesTable from './GamesTable';
import NewerOlder from '@ttac/shared/NewerOlder';
import BlitzStandingsTable from '@ttac/shared/BlitzStandingsTable';
import GamesFilterBar from './GamesFilterBar';
import { catalogueHref } from '../lib/catalogue-view';
import { bracketHref } from '../lib/bracket';
import { Flag } from './PlayerMarks';
import Waiting from './Waiting';
import './Blitz.css';
import Message from './Message';
import { useFound, useKeptFound } from './useLoad';
import PageHeader from '@ttac/shared/PageHeader';
import HelpButton from './HelpButton';
import Panel from './Panel';
import PanelHeader from './PanelHeader';
import Panels from './Panels';
import ScrollTable from './ScrollTable';
import { faqTournamentHref } from '../lib/tournament-faq';

type BlitzRound = components['schemas']['BlitzRound'];
type BlitzStanding = components['schemas']['BlitzStanding'];

/** BlitzPage shows the edition the address names, or the list of every edition. */
export default function BlitzPage({ apiUrl }: { apiUrl: string }) {
  const [at] = useState(() => editionParams(new URLSearchParams(window.location.search)));
  return at === null ? <BlitzList apiUrl={apiUrl} /> : <EditionPage apiUrl={apiUrl} slug={at.slug} edition={at.edition} />;
}

function Header() {
  return (
    <PageHeader
      icon="⚡"
      title={tr('Blitz')}
      subtitle={tr("Blitz tournaments run by the community's organisers: Super Blitz games, a round a week. Who is in, who plays whom, the results and the standings.")}
    />
  );
}

function BlitzList({ apiUrl }: { apiUrl: string }) {
  const load = useFound('blitz', () => blitzEditions(apiUrl));
  return (
    <>
      <Header />
      {load.kind !== 'ready' ? (
        <Waiting load={load} what="the blitz tournaments" />
      ) : (
        <Panel id="blitz-editions" title={tr('Tournaments')}>
          {load.data.editions.length === 0 && <p className="muted">{tr('No blitz tournament is running yet.')}</p>}
          {load.data.editions.length > 0 && <EditionsTable editions={load.data.editions} />}
        </Panel>
      )}
    </>
  );
}

/** EditionsTable lists every blitz edition, newest first, sortable by any column. */
function EditionsTable({ editions }: { editions: BlitzEditions['editions'] }) {
  const [rows, sort, sortBy] = useSort(editions, EDITION_COLUMNS);
  return (
    <ScrollTable label={tr('Blitz tournaments')}>
      <table className="leaderboard-table blitz-table">
        <caption>{tr('Every blitz tournament, newest edition first')}</caption>
        <thead>
          <tr>
            <SortHeader col="tournament" sort={sort} onSort={sortBy}>
              {tr('Tournament')}
            </SortHeader>
            <SortHeader col="edition" sort={sort} onSort={sortBy}>
              {tr('Edition')}
            </SortHeader>
            <SortHeader col="format" sort={sort} onSort={sortBy}>
              {tr('Format')}
            </SortHeader>
            <SortHeader col="reached" sort={sort} onSort={sortBy}>
              {tr('Reached')}
            </SortHeader>
            <SortHeader col="players" sort={sort} onSort={sortBy} align="end">
              {tr('Players')}
            </SortHeader>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={`${r.tournament}/${r.edition}`}>
              <th scope="row">
                <a href={editionHref(r.tournament, r.edition)}>{r.name}</a>
              </th>
              <td>{r.edition}</td>
              <td>{formatLabel(r.format)}</td>
              <td>{reachedLabel(r.round, r.format, r.champion)}</td>
              <td className="num">{r.entrants}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </ScrollTable>
  );
}

function EditionPage({ apiUrl, slug, edition }: { apiUrl: string; slug: string; edition: string }) {
  const [hash, setHash] = useHash();
  // Asked again after the player answers, so their match shows at once.
  const [asked, setAsked] = useState(0);
  // What the api says to this viewer: undefined while asking, null for nobody signed in.
  const [mine, setMine] = useState<MyBlitz | null | undefined>(undefined);
  // The dialog opens at its top from the header, or at "How ties are broken" from the standings.
  const [howPaired, setHowPaired] = useState<{ opener: HTMLElement; at: 'top' | 'ties' } | null>(null);
  const [joined, setJoined] = useState<{ opener: Opener; waiting: boolean } | null>(null);
  // After the player's own change, read past the browser's cached copy, so the page shows it.
  const load = useKeptFound(JSON.stringify([slug, edition, asked]), () => blitzEdition(apiUrl, slug, edition, asked > 0 ? revalidating() : fetch));
  if (load.kind === 'missing') {
    return (
      <>
        <Header />
        <Message><Tr text="No blitz tournament has that edition. <1>See every blitz tournament</1>." parts={[(words) => <a href="/blitz/">{words}</a>]} /></Message>
      </>
    );
  }
  if (load.kind !== 'ready') {
    return (
      <>
        <Header />
        <Waiting load={load} what="this edition" />
      </>
    );
  }
  const ed = load.data;
  const { newest, knockout } = splitRounds(ed.rounds);
  const latest = ed.rounds.length === 0 ? null : Math.max(...ed.rounds.map((r) => r.number));
  const countryOf = new Map(ed.standings.map((s) => [s.name, s.country]));
  const views = editionViews(ed.rounds);
  const swissTitle = standingsTitle(ed.format, knockout.length > 0);
  const panels: Record<EditionView, { label: string; panel: ReactNode }> = {
    placings: { label: tr('Placings'), panel: <PlacingsPanel placings={ed.placings} countryOf={countryOf} dropped={new Set(ed.standings.filter((s) => s.status === 'dropped').map((s) => s.name))} /> },
    standings: { label: swissTitle.label, panel: <StandingsPanel title={swissTitle} standings={ed.standings} scoring={scoringLine(ed.points, ed.fide_points)} fixedBy={ed.ranks_fixed_by} onHow={(e) => setHowPaired({ opener: e.currentTarget, at: 'ties' })} /> },
    pairings: { label: tr('Pairings'), panel: <PairingsPanel ed={ed} rounds={newest} you={yourRow(mine?.match ?? null)} signIn={asksToSignIn(mine, ed.champion)} /> },
    players: { label: tr('Players'), panel: <PlayersPanel entrants={ed.entrants} start={startLabel(ed.ranks_fixed_by)} /> },
  };
  return (
    <>
      <PageHeader
        back={{ href: '/blitz/', label: tr('Every blitz tournament') }}
        icon="⚡"
        title={`${ed.name} ${ed.edition}`}
        subtitle={`${formatLabel(ed.format)}. ${reachedLabel(latest, ed.format, ed.champion)}. ${resultsUpdated(ed.results_updated_at, viewerZone())}`}
      >
        <ul className="blitz-pairing-lines">
          <li>{tr('Round 1: {first}', { first: roundLine(ed.pairing.first, ed.pairing.first_order) })}</li>
          {ed.format.swiss_rounds > 1 && <li>{tr('Later rounds: {later}', { later: roundLine(ed.pairing.later, ed.pairing.later_order) })}</li>}
        </ul>
        <button type="button" className="btn-antique blitz-how-paired" onClick={(e) => setHowPaired({ opener: e.currentTarget, at: 'top' })}>
          {tr('How pairings and ties are calculated')}
        </button>
      </PageHeader>
      {howPaired !== null && <HowPairedDialog ed={ed} opener={howPaired.opener} at={howPaired.at} onClose={() => setHowPaired(null)} />}
      <Panels>
        <SignUpBox
          apiUrl={apiUrl}
          tournament={slug}
          season={edition}
          signUps={ed.sign_ups}
          entered={ed.entrants.length}
          paired={ed.rounds.length > 0}
          onChanged={() => setAsked((n) => n + 1)}
          onJoined={(opener, waiting) => setJoined({ opener, waiting })}
        />
        {joined !== null && <BlitzAlertsSheet apiUrl={apiUrl} opener={joined.opener} waiting={joined.waiting} onClose={() => setJoined(null)} />}
        {ed.rounds.length === 0 && ed.sign_ups.state === 'closed' && (
          <Panel id="blitz-not-started" title={tr('Pairing not started')}>
            <p className="blitz-intro">{tr("Round 1's pairings, the results and the standings appear here once the organisers publish them.")}</p>
          </Panel>
        )}
        {knockout.length > 0 && (
          <Panel
            id="blitz-knockout"
            title={tr('Knockout')}
            aside={
              <HelpButton label={tr('How the knockout works')} title={tr('Knockout')} id="blitz-knockout-help">
                <p>
                  {ed.format.stepladder
                    ? tr('Seeds 5 to 8 play first, seeds 3 and 4 join in the second round, and seeds 1 and 2 in the semi-finals. The higher of the two joining chooses which winner to meet.')
                    : tr('The best seed meets the worst, and the winners of neighbouring matches meet next, through to the final.')}
                </p>
                <p>{knockoutRule(knockout)}</p>
                <p>{tr('Its games are under Pairings, with the Swiss rounds, and where everyone finished under Placings.')}</p>
              </HelpButton>
            }
          >
            {ed.champion !== null && (
              <p className="blitz-champion">
                {tr('Champion:')}{' '}
                <span className="blitz-flag">
                  <Flag country={countryOf.get(ed.champion) ?? null} />
                </span>
                <strong>{ed.champion}</strong>
              </p>
            )}
            <p className="blitz-intro">
              {ed.format.stepladder
                ? tr('Stepladder finals for the top {players}, seeded by the Swiss standings.', { players: ed.format.knockout_size })
                : tr('A knockout for the top {players}, seeded by the Swiss standings.', { players: ed.format.knockout_size })}
            </p>
            {ed.bracket && (
              <p className="blitz-intro">
                <a href={bracketHref(ed.tournament, ed.edition)}>{tr('Go to bracket view')}</a>
              </p>
            )}
          </Panel>
        )}
        <YourBlitzGame apiUrl={apiUrl} slug={slug} edition={edition} entrants={ed.entrants} onChanged={() => setAsked((n) => n + 1)} onSeen={setMine} />
          <SubTabs name={tr('Placings, pairings, standings and players')} label={tr('Show')} tabs={views.map((v) => ({ value: v, ...panels[v] }))} chosen={hashTab(views, hash) ?? openingView(ed.rounds, ed.champion)} onChoose={setHash} />
      </Panels>
    </>
  );
}

/** HowPairedDialog explains how the edition's rounds are paired (its settings, and the rules every method keeps) and how ties in the standings are broken; opened at the top, or at the ties (at). */
function HowPairedDialog({ ed, opener, at, onClose }: { ed: BlitzEdition; opener: HTMLElement; at: 'top' | 'ties'; onClose: () => void }) {
  const notes = pairingNotes(ed);
  const box = useRef<HTMLDialogElement>(null);
  const ties = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (at === 'ties') {
      ties.current?.scrollIntoView();
      ties.current?.focus();
    }
  }, [at]);
  return (
    <Sheet dialog={box} id="how-paired" title={tr('How pairings and ties are calculated')} opener={opener} onClose={onClose}>
      <div className="sheet-body">
        {notes.methods.map((m) => (
          <p key={m.when} className="site-dialog-text">
            <strong>
              {m.when}: {m.label}.
            </strong>{' '}
            {m.about}
          </p>
        ))}
        {notes.rules.map((r) => (
          <p key={r} className="site-dialog-text">
            {r}
          </p>
        ))}
        <p className="site-dialog-text" ref={ties} tabIndex={-1}><Tr text="<1>How ties are broken.</1> Players on the same points are separated by these steps, each only when the ones before leave them level:" parts={[(words) => <strong>{words}</strong>]} /></p>
        <ol className="site-dialog-text blitz-paired-list">
          {TIE_BREAKS.map((t) => (
            <li key={t.label}>
              <strong>{t.label}:</strong> {t.about}
            </li>
          ))}
        </ol>
        <p className="site-dialog-text">{UNPLAYED_NOTE}</p>
        <p className="site-dialog-text"><Tr text="The tournament's full rules are in the <1>tournaments FAQ</1>." parts={[(words) => <a href={faqTournamentHref(ed.tournament)}>{words}</a>]} /></p>
      </div>
    </Sheet>
  );
}

/** PlacingsPanel lists every entrant by place once the knockout has begun: shared places as a range, knockout players with their seeds, and a note under those still playing for their place or dropped. */
function PlacingsPanel({ placings, countryOf, dropped }: { placings: BlitzEdition['placings']; countryOf: Map<string, string | null>; dropped: Set<string> }) {
  return (
    <section aria-labelledby="blitz-placings">
      <PanelHeader id="blitz-placings" title={tr('Placings')} />
      <ScrollTable label={tr('Placings')}>
        <table className="leaderboard-table blitz-table">
          <caption>{tr('Where everyone finished: the knockout decides its places, the Swiss standings the rest')}</caption>
          <thead>
            <tr>
              <th scope="col" className="num">
                {tr('Place')}
              </th>
              <th scope="col">{tr('Player')}</th>
            </tr>
          </thead>
          <tbody>
            {placings.map((p) => {
              const note = placingNote(p, dropped.has(p.name));
              return (
                <tr key={p.name}>
                  <td className="num">{placeLabel(p.place_from, p.place_to)}</td>
                  <th scope="row">
                    <span className="blitz-flag">
                      <Flag country={countryOf.get(p.name) ?? null} />
                    </span>
                    {seededName(p.name, p.seed)}
                    {note !== '' && <span className="blitz-note">{note}</span>}
                  </th>
                </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollTable>
    </section>
  );
}

/** StandingsPanel shows the standings by rank, with how the edition scores, a marker before the ranks the lot or the seed ordered (fixedBy: what fixed the starting ranks, null before round 1), the starting ranks once fixed, the tie-breaks on request, and a button to how ties are broken (onHow). */
function StandingsPanel({ title, standings, scoring, fixedBy, onHow }: { title: { label: string; caption: string }; standings: BlitzStanding[]; scoring: string; fixedBy: 'rating' | 'lot' | null; onHow: (e: React.MouseEvent<HTMLButtonElement>) => void }) {
  const [tieBreaks, setTieBreaks] = useState(false);
  return (
    <section aria-labelledby="blitz-standings">
      <PanelHeader id="blitz-standings" title={title.label} />
      <div className="blitz-table-bar">
        <span className="blitz-scoring">{scoring}</span>
        <span className="blitz-table-controls">
          <label className="blitz-toggle">
            <input type="checkbox" checked={tieBreaks} onChange={(e) => setTieBreaks(e.target.checked)} /> {tr('Show tie-breaks')}
          </label>
          <button type="button" className="btn-text" onClick={onHow}>
            {tr('How ties are broken')}
          </button>
        </span>
      </div>
      <ScrollTable label={tr('Standings')}>
        <table className="leaderboard-table blitz-table blitz-standings">
          <caption>{title.caption}</caption>
          <BlitzStandingsTable
            standings={standings}
            fixedBy={fixedBy}
            tieBreaks={tieBreaks}
            marks={(s) => (
              <span className="blitz-flag">
                <Flag country={s.country} />
              </span>
            )}
          />
        </table>
      </ScrollTable>
      {fixedBy !== null && standings.some((s) => s.place_from !== s.place_to) && (
        <p className="blitz-footnote">
          <span className="blitz-draw">*</span> {tr('Equal on every tie-break; ordered by {tie}.', { tie: lastTieBreak(fixedBy) })}
        </p>
      )}
    </section>
  );
}

/** PlayersPanel shows the entrants still in, in sign-up order, with their time zones, ratings and, once round 1 fixed them, starting ranks (start: the column's heading). */
function PlayersPanel({ entrants, start }: { entrants: BlitzEdition['entrants']; start: string | null }) {
  const [rows, sort, sortBy] = useSort(entrants, ENTRANT_COLUMNS);
  return (
    <section aria-labelledby="blitz-entrants">
      <PanelHeader id="blitz-entrants" title={tr('Players')} />
      <p className="blitz-intro">{tr('{count} in. Ratings are the 2-player community rating of the current run; a dash means not rated yet.', { count: entrants.length })}</p>
      {entrants.length > 0 && (
        <ScrollTable label={tr('Players')}>
          <table className="leaderboard-table blitz-table">
            <caption>{tr('The players still in, in sign-up order')}</caption>
            <thead>
              <tr>
                <SortHeader col="player" sort={sort} onSort={sortBy}>
                  {tr('Player')}
                </SortHeader>
                <SortHeader col="zone" sort={sort} onSort={sortBy}>
                  {tr('Time zone')}
                </SortHeader>
                <SortHeader col="rating" sort={sort} onSort={sortBy} align="end">
                  {tr('Rating')}
                </SortHeader>
                {start !== null && (
                  <SortHeader col="start" sort={sort} onSort={sortBy} align="end">
                    {start}
                  </SortHeader>
                )}
              </tr>
            </thead>
            <tbody>
              {rows.map((e) => (
                <tr key={e.name}>
                  <th scope="row">
                    <span className="blitz-flag">
                      <Flag country={e.country} />
                    </span>
                    {e.name}
                  </th>
                  <td>{zoneLabel(e.zone, e.utc_offset)}</td>
                  <td className="num">{ratingText(e.rating)}</td>
                  {start !== null && <td className="num">{e.starting_rank ?? '–'}</td>}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollTable>
      )}
    </section>
  );
}

/** PairingsPanel lists every round's games, Swiss and knockout, as the games list does: narrowed by round (the latest at first), player and replay code, a page at a time, the signed-in player's game marked; and, when signIn, asks a visitor to sign in to report. */
function PairingsPanel({ ed, rounds, you, signIn }: { ed: BlitzEdition; rounds: BlitzRound[]; you: YourRow | null; signIn: boolean }) {
  const [filter, setFilter] = useState<BlitzGamesFilter>({ round: rounds[0]?.number ?? null, player: '', coded: false, page: 1 });
  const [sort, setSort] = useState<Sort<GamesColumn>>(null);
  const narrow = (next: Partial<BlitzGamesFilter>) => setFilter((f) => ({ ...f, ...next, page: next.page ?? 1 }));
  const sortBy = (col: GamesColumn) => {
    setSort((s) => nextSort(s, col, BLITZ_GAME_COLUMNS));
    narrow({});
  };
  const zone = viewerZone();
  const games = blitzGames(rounds, ed.format, filter, zone, you, sort);
  return (
    <section aria-labelledby="blitz-rounds">
      <PanelHeader id="blitz-rounds" title={tr('Pairings and results')}>
        <span className="tag">{gamesTag(games.games, games.coded, filter.coded)}</span>
      </PanelHeader>
      {signIn && <SignInNote lead={tr('Playing in this tournament?')} text="<1>Sign in</1> to play your game." />}
      <GamesFilterBar players={ed.entrants.map((e) => e.name)} player={filter.player} onPlayer={(player) => narrow({ player })} coded={filter.coded} onCoded={(coded) => narrow({ coded })}>
        <label>
          <span>{tr('Round')}</span>
          <select className="input-antique" id="games-round" value={filter.round ?? ''} onChange={(e) => narrow({ round: e.target.value === '' ? null : Number(e.target.value) })}>
            <option value="">{tr('All rounds')}</option>
            {roundOptions(rounds, ed.format).map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
      </GamesFilterBar>
      <p className="records-intro"><Tr text="Who plays whom and how each game went, ratings beside the names. Opponents agree a time in Your game, once signed in, or through the official <1>TTA Discord</1>. Dates are on your clocks ({zone}). Click a code to copy it. A recorded game is on the <2>tournament's page</2> too." parts={[(words) => <a href={TTA_DISCORD}>{words}</a>, (words) => <a href={catalogueHref(ed.tournament)}>{words}</a>]} values={{ zone }} /></p>
      <GamesTable caption={tr('The games these filters keep, latest round first')} context={tr('Round')} rows={games.rows} empty={tr('No games match these filters.')} sort={sort} onSort={sortBy} />
      <NewerOlder page={games.page} pages={games.pages} onPage={(page) => narrow({ page })} />
      {notPlaying(rounds, filter.round, ed.format).map((r) => (
        <p key={r.round} className="blitz-intro">{tr('Not playing in {round}: {players}.', { round: r.round, players: r.names.join(', ') })}</p>
      ))}
    </section>
  );
}
