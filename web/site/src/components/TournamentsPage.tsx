/** The Tournaments page: every tournament with games, or one tournament's champions, stages and games. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useRef, useState, type ReactNode } from 'react';
import SubTabs, { useHash, type Tab } from '@ttac/shared/SubTabs';
import { hashTab } from '@ttac/shared/tabs';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { catalogue, catalogueTournament, currentRun, tournamentSeries, type Catalogue, type CatalogueGroup, type CatalogueSeason, type CatalogueTournament } from '@ttac/shared/ratings';
import { catalogueChildren, cardTitle, everyTournamentCards, groupPath, groupRows, ownOrGroupCard, tournamentsUnder, type Tree, type TreeCard } from '../lib/catalogue-tree';
import { MAJORS, majorName } from '../lib/tournament-series';
import { SeriesSections } from './TournamentSeriesPage';
import TournamentCard from './TournamentCard';
import TournamentHero from './TournamentHero';
import RegulationsPanel from './RegulationsPanel';
import TrophyboardPanel from './TrophyboardPanel';
import GameRecordsPanel from './GameRecordsPanel';
import StoriesPanel from './StoriesPanel';
import { ladderBoard, podiumBoard } from '../lib/trophyboard';
import { cardView } from '../lib/tournament-card';
import TournamentGames from './TournamentGames';
import { bracketHref } from '../lib/bracket';
import { cgeButtons, activeYears, catalogueHref, CGE_COLUMNS, cgeRows, entryRows, hasPodiums, latestPodium, placeLabel, placeNames, placeShared, seasonDates, seasonName, stageName } from '../lib/catalogue-view';
import { ratedInLists } from '../lib/leaderboard-view';
import { tournamentParam } from '@ttac/shared/ratings';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';
import { waitingText } from '../lib/waiting';
import { count, counted, plural } from '@ttac/shared/numbers';
import Message from './Message';
import { useFound, useLoad } from './useLoad';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import Panels from './Panels';
import SeasonPick from './SeasonPick';
import Note from '@ttac/shared/Note';
import ScrollTable from './ScrollTable';
import ShowAll from './ShowAll';
import { shownRows } from '../lib/show-all';
import { statusClass } from '@ttac/shared/status';
import { seasonStatus, stageDetail, stateLabel, stateTone, statusLine } from '../lib/progress';
import StageGroupsSheet from './StageGroupsSheet';
import { RevealButton, SpoilerButton } from './Spoilers';
import { useRevealed } from './useSpoilers';
import HelpButton from './HelpButton';
import ChipCounts from './ChipCounts';
import CurrentLinks from './CurrentLinks';
import SeasonTables from './SeasonTables';
import { parseTablesView, pickable, tablesHref } from '../lib/season-tables';
import { openingTab, TOURNAMENT_TABS, type TournamentTab } from '../lib/tournament-tabs';
import { inFaq, rulesOnPage } from '../lib/tournament-faq';

/** TournamentsPage shows the group or tournament the address names (?t=), or the list of every tournament. */
export default function TournamentsPage({ apiUrl }: { apiUrl: string }) {
  const [slug] = useState(() => tournamentParam(new URLSearchParams(window.location.search)));
  return slug === null ? <TournamentList apiUrl={apiUrl} /> : <TournamentOrGroup apiUrl={apiUrl} slug={slug} />;
}

/** loadCatalogue is the catalogue of the current run, the one request Every Tournament and the paths share. */
function loadCatalogue(apiUrl: string) {
  return currentRun(apiUrl).then((r) => catalogue(apiUrl, r.run_id));
}

/** TournamentOrGroup asks for the catalogue first, then shows slug's group page, or else its tournament page with the
 * groups it sits in. */
function TournamentOrGroup({ apiUrl, slug }: { apiUrl: string; slug: string }) {
  const tree = useFound('catalogue', () => loadCatalogue(apiUrl));
  if (tree.kind === 'loading') return <Waiting load={tree} what="this tournament" />;
  const ready = tree.kind === 'ready' ? tree.data : null;
  const group = ready?.groups.find((g) => g.slug === slug);
  if (ready !== null && group !== undefined) return <GroupDetail tree={ready} group={group} />;
  return <TournamentDetail apiUrl={apiUrl} slug={slug} tree={ready} />;
}

/** Trail links Every Tournament and then each group in path, in a page header's line. */
function Trail({ path }: { path: readonly CatalogueGroup[] }) {
  return (
    <>
      <a href={catalogueHref()}>{tr('Every tournament')}</a>
      {path.map((g) => (
        <span key={g.slug}>
          {' › '}
          <a href={catalogueHref(g.slug)}>{g.name}</a>
        </span>
      ))}
    </>
  );
}

/** TreeCards shows a card for each of cards, a group's or a tournament's. */
function TreeCards({ cards }: { cards: readonly TreeCard[] }) {
  return (
    <div className="series-grid">
      {cards.map((c) =>
        c.kind === 'group' ? (
          <TournamentCard
            key={c.group.slug}
            href={catalogueHref(c.group.slug)}
            name={cardTitle(c)}
            card={cardView(c.group.card)}
            rows={groupRows(c.group, c.tournaments)}
            cta={tr('View Tournaments')}
          />
        ) : (
          <TournamentCard
            key={c.entry.slug}
            href={catalogueHref(c.entry.slug)}
            name={cardTitle(c)}
            card={cardView(c.entry.card)}
            rows={entryRows(c.entry)}
            cta={majorName(c.entry.slug) !== undefined ? tr('View Champions, Rules & Games') : tr('View Champions & Games')}
          />
        ),
      )}
    </div>
  );
}

/** GroupDetail is a group's page: its card and figures, then a card for each group and tournament in it. */
function GroupDetail({ tree, group }: { tree: Tree; group: CatalogueGroup }) {
  const card = cardView(group.card);
  const rows = groupRows(group, tournamentsUnder(tree, group.slug));
  return (
    <>
      <TournamentHero
        card={card}
        title={group.name}
        subtitle={
          <>
            {card.subtitle !== null && <>{card.subtitle} · </>}
            <Trail path={groupPath(tree, group.parent)} /> · <a href="/tournaments/hall-of-fame/">{tr('Hall of Fame')}</a>
          </>
        }
        facts={[
          ...rows.map(([label, value]) => ({ label, value })),
          ...(card.cadence !== null ? [{ label: tr('Cadence & Schedule'), value: card.cadence, words: true }] : []),
        ]}
      />
      <Panels>
        <TreeCards cards={catalogueChildren(tree, group.slug)} />
      </Panels>
    </>
  );
}


function Missing() {
  return (
    <Message><Tr text="No tournament has that name. <1>See every tournament</1>." parts={[(words) => <a href={catalogueHref()}>{words}</a>]} /></Message>
  );
}

function TournamentList({ apiUrl }: { apiUrl: string }) {
  const load = useFound('catalogue', () => loadCatalogue(apiUrl));
  return (
    <>
      <PageHeader
        icon="📜"
        title={tr('Every Tournament')}
        subtitle={tr("Every tournament in the record, with its seasons, games and players. The Hall of Fame's series pages hold the trophyboards; here is each tournament's history, season by season.")}
      />
      {load.kind !== 'ready' ? (
        load.kind === 'missing' ? <Missing /> : <Waiting load={load} what="the tournaments" />
      ) : (
        <Panels>
          <TreeCards cards={everyTournamentCards(load.data)} />
          <CgeList data={load.data} />
        </Panels>
      )}
    </>
  );
}

/** CgeList lists CGE's tournaments that the site shows, by name until a column is chosen: each of ours once, linked as its card, and the rest as CGE has them. */
function CgeList({ data }: { data: Catalogue }) {
  const [expanded, setExpanded] = useState(false);
  const [rows, sort, onSort] = useSort(cgeRows(data.tournaments, data.cge_tournaments), CGE_COLUMNS, { col: 'name', desc: false });
  return (
    <Panel id="cge-tournaments" title={tr('Tournaments on CGE')} aside={<span className="tag">{tr('{count} tournaments', { count: count(rows.length) })}</span>}>
      <p className="records-intro">
        {tr("The tournaments on CGE's site that count towards the ratings, each of ours once: its page lists its seasons and their tournaments on CGE. One marked (Not Rated) is shown but does not count.")}
      </p>
      <ScrollTable label={tr('Tournaments')}>
        <table className="leaderboard-table trophy-table">
          <caption className="records-intro">{tr('Tournaments on CGE; each column sorts')}</caption>
          <thead>
            <tr>
              <SortHeader col="name" sort={sort} onSort={onSort}>
                {tr('Tournament')}
              </SortHeader>
              <SortHeader col="organiser" sort={sort} onSort={onSort}>
                {tr('Organiser')}
              </SortHeader>
              <SortHeader col="years" sort={sort} onSort={onSort} align="center">
                {tr('Years')}
              </SortHeader>
              <th>{tr('Status')}</th>
            </tr>
          </thead>
          <tbody>
            {shownRows(rows, expanded).map((r) => (
              <tr key={r.key}>
                <td>
                  <a href={r.href} rel="noopener noreferrer">
                    {r.name}
                  </a>
                </td>
                <td>{r.organiser}</td>
                <td className="cell-date">{r.years}</td>
                <td className="cell-nowrap">
                  {r.state === null ? <span className="cell-muted">—</span> : <span className={statusClass(stateTone(r.state))}>{stateLabel(r.state)}</span>}{' '}
                  <HelpButton label={tr('More about {name}', { name: r.name })} title={r.name} id={`cge-${rows.indexOf(r)}`}>
                    <p>
                      {r.parts.length === 1 ? tr('Its tournament on CGE, newest first:') : tr('Its tournaments on CGE, newest first:')}
                    </p>
                    {r.parts.map((part) => (
                      <p key={part.url}>
                        {part.name} · {part.years}
                        {part.state !== null && ` · ${stateLabel(part.state)}`}
                        {part.stage !== '' && ` · ${part.stage}`} ·{' '}
                        <a href={part.url} target="_blank" rel="noopener noreferrer" className="cge-link">
                          CGE ↗
                        </a>
                      </p>
                    ))}
                  </HelpButton>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      <ShowAll total={rows.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
    </Panel>
  );
}

/** TournamentDetail is a tournament's page; tree, once loaded, names the groups it sits in. */
function TournamentDetail({ apiUrl, slug, tree }: { apiUrl: string; slug: string; tree: Tree | null }) {
  const content = MAJORS.find((m) => m.slug === slug);
  const load = useFound(slug, () => currentRun(apiUrl).then((r) => catalogueTournament(apiUrl, r.run_id, slug).then((t) => ({ run: r.run_id, t }))));
  if (load.kind === 'missing') return <Missing />;
  if (load.kind !== 'ready') return <Waiting load={load} what="this tournament" />;
  const { run, t } = load.data;
  const games = t.seasons.reduce((n, s) => n + s.games, 0);
  // Whether the FAQ holds it comes with the tree; until then its rules wait, rather than show the full box and change.
  const rules = tree === null ? null : rulesOnPage(t, inFaq(tree, t.slug));
  const regulations = rules === null ? null : <RegulationsPanel rules={rules} rated={t.rated} />;
  const path = tree === null ? [] : groupPath(tree, tree.tournaments.find((e) => e.slug === t.slug)?.parent ?? '');
  const card = cardView(ownOrGroupCard(t.card, path));
  return (
    <>
      <TournamentHero
        card={card}
        title={content?.name ?? t.name}
        outside={cgeButtons(t.seasons)}
        subtitle={
          <>
            {card.subtitle !== null && <>{card.subtitle} · </>}
            <Trail path={path} /> ·{' '}
            <a href="/tournaments/hall-of-fame/">{tr('Hall of Fame')}</a>
            {t.bracket && (
              <>
                {' · '}
                <a href={bracketHref(t.slug)}>{tr('See the bracket')}</a>
              </>
            )}
            <CurrentLinks apiUrl={apiUrl} slug={t.slug} />
          </>
        }
        facts={[
          { label: tr('Active History'), value: activeYears(t.seasons) },
          { label: tr(plural(t.seasons.length, t.season_name)), value: count(t.seasons.length) },
          { label: tr('Recorded Database Matches'), value: count(games) },
          ...(card.cadence !== null ? [{ label: tr('Cadence & Schedule'), value: card.cadence, words: true }] : []),
        ]}
      />
      {t.seasons.length === 0 ? (
        <Panels>
          <Note title={tr('No games yet')}>
            {tr('Its seasons, games and players appear here once its first games are played and counted.')}
          </Note>
          {regulations}
          <StoriesPanel stories={t.stories} />
        </Panels>
      ) : (
        <TournamentTabs apiUrl={apiUrl} run={run} t={t} regulations={regulations} />
      )}
    </>
  );
}

/** TournamentTabs is what a tournament with seasons holds, a part to a tab; a tab asks for its data once it is first opened. */
function TournamentTabs({ apiUrl, run, t, regulations }: { apiUrl: string; run: number; t: CatalogueTournament; regulations: ReactNode }) {
  const [opening] = useState(() => openingTab(window.location.hash, new URLSearchParams(window.location.search)));
  const [hash, setHash] = useHash();
  const chosen = hashTab(TOURNAMENT_TABS, hash) ?? opening;
  const [opened, setOpened] = useState<readonly TournamentTab[]>([chosen]);
  if (!opened.includes(chosen)) setOpened([...opened, chosen]);
  const [pick, setPick] = useState<{ season: string; n: number }>({ season: '', n: 0 });
  const pickSeason = (season: string) => {
    setHash('games');
    setPick((p) => ({ season, n: p.n + 1 }));
  };
  const staged = t.seasons.filter((s) => s.stages.length > 1 || s.stages[0]?.label !== '');
  const podium = hasPodiums(t.seasons);
  const tabled = t.seasons.filter((s) => s.tables);
  const chipped = t.seasons.filter((s) => s.chips);
  const tabs: Tab<TournamentTab>[] = [
    {
      value: 'champions',
      label: podium ? tr('Champions') : tr(plural(t.seasons.length, t.season_name)),
      panel: (
        <Panels>
          <Champions seasons={t.seasons} podium={podium} onPick={pickSeason} word={t.season_name} stageWord={t.stage_name} rated={t.rated} tables={tabled.length > 0 ? t.slug : undefined} />
          {chipped.length > 0 && <ChipCounts apiUrl={apiUrl} slug={t.slug} seasons={chipped} word={t.season_name} />}
          <Stages apiUrl={apiUrl} run={run} slug={t.slug} seasons={staged} seasonWord={t.season_name} stageWord={t.stage_name} rated={t.rated} />
        </Panels>
      ),
    },
    ...(tabled.length > 0 ? [{ value: 'tables' as const, label: tr('Season tables'), panel: <TablesPanel apiUrl={apiUrl} run={run} slug={t.slug} seasons={tabled} word={t.season_name} stageWord={t.stage_name} /> }] : []),
    {
      value: 'games',
      label: tr('Games'),
      panel: <TournamentGames apiUrl={apiUrl} run={run} slug={t.slug} seasons={t.seasons} players={t.players} pick={pick} seasonWord={t.season_name} stageWord={t.stage_name} />,
    },
    { value: 'records', label: tr('Records'), panel: <Records apiUrl={apiUrl} run={run} t={t} /> },
    ...(regulations !== null ? [{ value: 'rules' as const, label: tr('Rules'), panel: regulations }] : []),
  ];
  return <SubTabs name={tr('Tournament')} label={tr('Show')} tabs={tabs.map((tab) => (opened.includes(tab.value) ? tab : { ...tab, panel: null }))} chosen={chosen} onChoose={setHash} />;
}

/** Records is a tournament's trophyboard, stories and best seasons and games. */
function Records({ apiUrl, run, t }: { apiUrl: string; run: number; t: CatalogueTournament }) {
  const content = MAJORS.find((m) => m.slug === t.slug);
  const records = useLoad(String(content?.slug), content === undefined ? null : () => tournamentSeries(apiUrl, run, content.slug));
  return (
    <Panels>
      {content !== undefined ? (
        <SeriesSections content={content} data={records.kind === 'ready' ? records.data : null} waiting={waitingText(records, 'the records') ?? ''} stories={t.stories} />
      ) : (
        <>
          <TrophyboardPanel rows={t.ladder ? ladderBoard(t.top_tier_wins) : podiumBoard(t.seasons)} waiting={tr('Loading the records…')} />
          <StoriesPanel stories={t.stories} />
          <GameRecordsPanel
            records={t.game_records}
            waiting={tr('Loading the records…')}
            title={tr('Highest Single-Match Scores ({name})', { name: t.name })}
            intro={tr('Historic single-match cultural scoring peaks achieved in this tournament, from its official match logs with full opponent matchups.')}
            slug={t.slug}
          />
        </>
      )}
    </Panels>
  );
}

/** TablesPanel is the tables of one season: the one the address names, brought into view, or the latest. */
function TablesPanel({ apiUrl, run, slug, seasons, word, stageWord }: { apiUrl: string; run: number; slug: string; seasons: CatalogueSeason[]; word: string; stageWord: string }) {
  const [asked] = useState(() => parseTablesView(new URLSearchParams(window.location.search)));
  const [season, setSeason] = useState(asked?.season ?? seasons[seasons.length - 1]?.label ?? '');
  const panel = useRef<HTMLElement>(null);
  const at = season === asked?.season ? asked : undefined;
  const toPanel = () => panel.current?.scrollIntoView({ block: 'start' });
  return (
    <Panel id="tables" title={tr('Season tables')} ref={panel} aside={<SeasonPick id="tables-season" seasons={pickable(seasons, asked?.season)} value={season} word={word} onChange={setSeason} />}>
      <SeasonTables key={season} apiUrl={apiUrl} run={run} slug={slug} season={season} lastGame={seasons.find((s) => s.label === season)?.last_game ?? null} stageWord={stageWord} group={at?.group} player={at?.player} onLoaded={at?.group === '' ? toPanel : undefined} />
    </Panel>
  );
}

/** Champions lists seasons (in the tournament's word), newest first, with their podiums (when podium; the latest covered as a spoiler), figures and CGE pages; a season's name opens its games. */
function Champions({
  seasons,
  podium,
  onPick,
  word,
  stageWord,
  rated,
  tables,
}: {
  seasons: CatalogueSeason[];
  /** The tournament's slug, when its seasons have tables to link to. */
  tables?: string;
  podium: boolean;
  onPick: (season: string) => void;
  word: string;
  /** The tournament's word for a stage, for the stage a season being played is at. */
  stageWord: string;
  /** Whether the tournament's games are rated: each season then says which monthly lists they count in. */
  rated: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const covers = useRevealed<number>();
  const latest = podium ? latestPodium(seasons) : null;
  const lower = word.toLowerCase();
  const a = /^[aeiou]/.test(lower) ? 'an' : 'a';
  const place = (s: CatalogueSeason, n: number) => {
    const got = placeNames(s.podium, n);
    if (placeShared(s.podium, n)) return null;
    if (got.length === 0) return <span className="cell-muted">—</span>;
    if (s.label === latest && !covers.isShown(n)) return <RevealButton shown={false} what="player" onToggle={() => covers.toggle(n)} />;
    return got.map((p, i) => (
      <span key={`${p.name}-${p.final}`} className="champion-name">
        {i > 0 && ' · '}
        <PlayerLink name={p.name} />
        {p.final !== '' && <span className="cell-muted"> ({p.final})</span>}
      </span>
    ));
  };
  return (
    <Panel
      id="champions"
      title={tr('Champions & {seasons}', { seasons: tr(plural(seasons.length, word)) })}
      aside={
        <>
          <span className="tag">{counted(seasons.length, lower)}</span>
          {latest !== null && <SpoilerButton />}
        </>
      }
    >
      <ScrollTable label={tr('Champions')}>
        <table className="leaderboard-table trophy-table">
          <caption className="records-intro">
            {tr(podium ? `Each ${lower}'s top three, newest first; choose ${a} ${lower} to see its games` : `Newest first; choose ${a} ${lower} to see its games`)}
          </caption>
          <thead>
            <tr>
              <th>{tr(word)}</th>
              <th>{tr('Status')}</th>
              {podium && (
                <>
                  <th>{placeLabel(1)}</th>
                  <th>{placeLabel(2)}</th>
                  <th>{placeLabel(3)}</th>
                </>
              )}
              <th className="col-num">{tr('Games')}</th>
              <th className="col-num">{tr('Players')}</th>
              <th>CGE</th>
            </tr>
          </thead>
          <tbody>
            {shownRows([...seasons].reverse(), expanded).map((s) => (
              <tr key={s.label}>
                <td>
                  <button type="button" className="btn-text" onClick={() => onPick(s.label)} title={tr('Show the games of {label}', { label: seasonName(s.label, word) })}>
                    {seasonName(s.label, word)}
                  </button>
                  {tables !== undefined && s.tables && (
                    <>
                      {' · '}
                      <a href={tablesHref(tables, { season: s.label })}>{tr('Tables')}</a>
                    </>
                  )}
                </td>
                <td className="cell-nowrap">
                  {s.progress === null ? <span className="cell-muted">—</span> : <span className={statusClass(stateTone(s.progress.state))}>{stateLabel(s.progress.state)}</span>}{' '}
                  <HelpButton label={tr('More about {name}', { name: seasonName(s.label, word) })} title={seasonName(s.label, word)} id={`season-${seasons.indexOf(s)}`}>
                    {s.progress !== null && <p>{statusLine(seasonStatus(s, stageWord), s.progress)}</p>}
                    <p>
                      {s.first_game !== null ? tr('Played {dates}', { dates: seasonDates(s) }) : seasonDates(s)} · {counted(s.games, 'game')} · {counted(s.players, 'player')}
                    </p>
                    {s.organiser !== null && <p>{tr('Organised by {organiser}.', { organiser: s.organiser })}</p>}
                    {s.note !== null && <p>{s.note}</p>}
                    {rated && ratedInLists(s.first_game, s.last_game) !== '' && <p>{tr('Its games {counted}.', { counted: ratedInLists(s.first_game, s.last_game) })}</p>}
                  </HelpButton>
                </td>
                {podium && (
                  <>
                    <td className="champion-cell">{place(s, 1)}</td>
                    <td>{place(s, 2)}</td>
                    <td>{place(s, 3)}</td>
                  </>
                )}
                <td className="cell-num">{count(s.games)}</td>
                <td className="cell-num">{count(s.players)}</td>
                <td>
                  {s.cge_pages.length === 0 ? (
                    <span className="cell-muted">—</span>
                  ) : (
                    s.cge_pages.map((url, i) => (
                      <a key={url} href={url} target="_blank" rel="noopener noreferrer" className="cge-link">
                        {s.cge_pages.length > 1 ? `CGE ${i + 1}` : 'CGE'} ↗
                      </a>
                    ))
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      <ShowAll total={seasons.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
      {podium && (
        <p className="records-intro champions-note">
          {tr("A league's podium is its top division; a cup's is its final. A dash means we have not recorded it yet.")}
          {seasons.some((s) => [2, 3].some((n) => placeShared(s.podium, n))) && ` ${tr('A blank place was taken up by a tie above it.')}`}
        </p>
      )}
    </Panel>
  );
}

/** Stages lists the stages of the seasons played in several, one season at a time, the latest first shown, in the tournament's words. */
function Stages({
  apiUrl,
  run,
  slug,
  seasons,
  seasonWord,
  stageWord,
  rated,
}: {
  apiUrl: string;
  run: number;
  slug: string;
  seasons: CatalogueSeason[];
  seasonWord: string;
  stageWord: string;
  rated: boolean;
}) {
  const [label, setLabel] = useState(seasons[seasons.length - 1]?.label ?? '');
  const [expanded, setExpanded] = useState(false);
  const [groups, setGroups] = useState<{ stage: string; opener: HTMLElement } | null>(null);
  const s = seasons.find((x) => x.label === label) ?? seasons[seasons.length - 1];
  if (s === undefined) return null;
  return (
    <Panel id="stages" title={tr(plural(s.stages.length, stageWord))} aside={<SeasonPick id="stages-season" seasons={seasons} value={s.label} word={seasonWord} onChange={setLabel} />}>
      <p className="records-intro">
        {seasonName(s.label, seasonWord)}: {seasonDates(s)} · {counted(s.games, 'game')} · {counted(s.players, 'player')}
        {s.organiser !== null && ` · ${tr('organised by {organiser}', { organiser: s.organiser })}`}
        {rated && ratedInLists(s.first_game, s.last_game) !== '' && ` · ${tr('games {counted}', { counted: ratedInLists(s.first_game, s.last_game) })}`}
      </p>
      {s.note !== null && <Note>{s.note}</Note>}
      <ScrollTable label={tr('Results')}>
        <table className="leaderboard-table trophy-table">
          <caption className="records-intro">
            {tr('{stages} of {season}', { stages: tr(plural(s.stages.length, stageWord)), season: seasonName(s.label, seasonWord) })}
          </caption>
          <thead>
            <tr>
              <th>{tr(stageWord)}</th>
              <th>{tr('Status')}</th>
              <th className="col-num">{tr('Games')}</th>
              <th className="col-num">{tr('Players')}</th>
            </tr>
          </thead>
          <tbody>
            {shownRows(s.stages, expanded).map((st) => (
              <tr key={st.label}>
                <td>{stageName(st.label)}</td>
                <td className="cell-nowrap">
                  {st.progress === null ? <span className="cell-muted">—</span> : <span className={statusClass(stateTone(st.progress.state))}>{stateLabel(st.progress.state)}</span>}{' '}
                  <button
                    type="button"
                    className="btn-icon"
                    title={tr('More about {name}', { name: stageName(st.label) })}
                    aria-label={tr('More about {name}', { name: stageName(st.label) })}
                    onClick={(e) => setGroups({ stage: st.label, opener: e.currentTarget })}
                  >
                    ⓘ
                  </button>
                </td>
                <td className="cell-num">{count(st.games)}</td>
                <td className="cell-num">{count(st.players)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollTable>
      <ShowAll total={s.stages.length} expanded={expanded} onToggle={() => setExpanded(!expanded)} />
      {groups !== null && (
        <StageGroupsSheet
          apiUrl={apiUrl}
          run={run}
          slug={slug}
          season={s.label}
          stage={groups.stage}
          title={tr('{stages} of {season}', { stages: stageName(groups.stage), season: seasonName(s.label, seasonWord) })}
          lines={stageDetail(s.stages.find((st) => st.label === groups.stage) ?? { progress: null, first_game: null, last_game: null, games: 0, players: 0, note: null })}
          opener={groups.opener}
          onClose={() => setGroups(null)}
        />
      )}
    </Panel>
  );
}
