/** The community leaderboard page: standings, dynamic best-N highlights, and tournament or event columns. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useState, type ReactNode } from 'react';
import {
  communityEditions,
  communityLeaderboard,
  currentRun,
  type CommunityEditionItem,
  type CommunityLeaderboard as LeaderboardData,
  type CommunityRow,
} from '@ttac/shared/ratings';
import { Flag, TitleBadge } from './PlayerMarks';
import {
  columnTitle,
  countingColumns,
  editionFacts,
  editionLabel,
  editionToShow,
  matchesSearch,
  pageHolding,
  parseCommunityView,
  summaryTitle,
  titleMark,
  tournamentSums,
  whole,
  type CommunityView,
} from '../lib/community';
import './CommunityPage.css';
import Segmented from '@ttac/shared/Segmented';
import FindMe, { useMyPlayer, useOwnRow, type RowRef } from './FindMe';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import MetricCard, { MetricGrid } from './MetricCard';
import Panel from './Panel';
import Panels from './Panels';
import Inset from '@ttac/shared/Inset';
import Note from '@ttac/shared/Note';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';
import Pager from './Pager';
import ScrollTable from './ScrollTable';
import { count } from '@ttac/shared/numbers';
import { ColumnNote } from '@ttac/shared/Tip';
import { pageOf } from '../lib/games-table';
import { useLoad } from './useLoad';
import PageHeader from '@ttac/shared/PageHeader';
import { isTopThree, rank } from '../lib/leaderboard-display';


/** href is the page's address for a view, carrying edition, view, search and page. */
function href(view: CommunityView, change: Partial<CommunityView>): string {
  const v = { ...view, ...change };
  const q = new URLSearchParams({ edition: v.edition, view: v.view });
  if (v.search) q.set('q', v.search);
  if (change.page !== undefined) q.set('page', String(v.page));
  return `/tournaments/community/?${q}`;
}

function Score({ value, counting, tip }: { value: number | undefined | null; counting: boolean; tip: string }) {
  if (value === undefined || value === null || value <= 0) return <span className="score-empty">—</span>;
  return (
    <span className={counting ? 'score-counting' : 'score-dropped'} title={tip}>
      {whole(value)}
    </span>
  );
}

function Hero({
  data,
  editions,
  view,
}: {
  data: LeaderboardData;
  editions: CommunityEditionItem[];
  view: CommunityView;
}) {
  const top = data.rows[0];
  const events = data.categories.reduce((n, c) => n + c.columns.length, 0);
  const info = data.info;

  return (
    <Panel label={tr('Leaderboard edition')}>
      <div className="comm-edition">
        <div className="comm-maintainer">
          <Note>
            <p>
              <span className="tag">{info.badge || '🛡️ Circuit Maintainer'}</span>
            </p>
            <p>
              <Tr
                text="This official leaderboard is curated and maintained by <1>{maintainer}</1> • {note}"
                parts={[(words) => <strong>{words}</strong>]}
                values={{ maintainer: <PlayerLink name={info.maintainer}>{info.maintainer}</PlayerLink>, note: info.maintainer_note }}
              />
            </p>
          </Note>
        </div>
        <div className="edition-selector-bar">
          <span className="edition-label">📅 {tr('Leaderboard Edition:')}</span>
          <Segmented
            label={tr('Leaderboard edition')}
            options={editions.map((e) => ({ value: e.slug, label: editionLabel(e), title: e.title }))}
            value={view.edition}
            link={(edition) => ({ href: href(view, { edition }) })}
          />
        </div>
        <MetricGrid>
          <MetricCard label={tr('Ranked Competitors')} value={count(data.rows.length)} tone="gold" />
          <MetricCard label={tr('Tracked Events ({count} Tiers)', { count: data.categories.length })} value={events} tone="gold" />
          <MetricCard label={tr('#1 Rank ({points} pts)', { points: whole(top?.points ?? 0) })} value={<PlayerLink name={top?.name ?? '—'} />} tone="gold" />
          <MetricCard
            label={info.wc_desc || tr('Reigning World Champion')}
            value={
              info.wc ? (
                <PlayerLink name={info.wc}>
                  <TitleBadge title={{ code: 'WC' }} /> {info.wc}
                </PlayerLink>
              ) : (
                '—'
              )
            }
            tone={info.wc ? 'gold' : 'muted'}
          />
        </MetricGrid>
      </div>
    </Panel>
  );
}

function Explainers({ data }: { data: LeaderboardData }) {
  const facts = editionFacts(data);
  const count = facts.counting;
  return (
    <div className="explainer-cards">
      <Panel id="best-rule" icon="📜" title={tr('The Best-{count} Point System', { count })} stripe="gold" holds="text">
        <p><Tr text="The Community Leaderboard ranks players by cumulative performance across the circuit. To reward peak mastery while preventing burnout, rankings operate on a strict <1>Best-{count} Rule</1>:" parts={[(words) => <strong>{words}</strong>]} values={{ count }} /></p>
        <ul>
          <li><Tr text="<1>Top {count} Scores Count</1>: A player's total is the sum of their {count} highest-scoring tournament finishes across all {slots} active event slots." parts={[(words) => <strong>{words}</strong>]} values={{ count, slots: facts.slots }} /></li>
          <li><Tr text="<1>Participation Protected</1>: If a competitor has played in {count} or fewer events, all scores sum normally. Any scores beyond the {count}th are dropped—ensuring players can freely compete without risking their placement." parts={[(words) => <strong>{words}</strong>]} values={{ count }} /></li>
          <li><Tr text="<1>Visual Cues</1>: In the table, counting scores are highlighted in <2>gold boxes</2>, while dropped scores are faded." parts={[(words) => <strong>{words}</strong>, (words) => <span className="score-counting">{words}</span>]} /></li>
        </ul>
      </Panel>
      <Panel id="event-slots" icon="🏆" title={tr('Tracked Event Slots & Point Tiers')} stripe="gold" holds="text">
        <p>{tr('This edition covers {slots} event slots in {tiers} tiers:', { slots: facts.slots, tiers: facts.tiers })}</p>
        <ul>
          {facts.lines.map((t) => (
            <li key={t.name}>
              <strong>{t.name}</strong>
              {t.events && ` – ${t.events}`}
              {t.maxPts !== null && `: ${t.maxPts} pts max${t.each ? ' each' : ''}`}
            </li>
          ))}
        </ul>
      </Panel>
    </div>
  );
}

function Controls({ view, slots, names, findMe }: { view: CommunityView; slots: number; names: SearchPlayer[]; findMe: ReactNode }) {
  return (
    <div className="view-bar comm-controls">
      <form method="get" action="/tournaments/community/" className="comm-search-form">
        <input type="hidden" name="view" value={view.view} />
        <input type="hidden" name="edition" value={view.edition} />
        <PlayerSearch players={names} value={view.search} name="q" />
        {view.search && (
          <a href={href(view, { search: '' })} className="btn-quiet">
            {tr('Clear')}
          </a>
        )}
        {findMe}
      </form>
      <Segmented
        label={tr('View')}
        options={[
          { value: 'standard', label: `📊 ${tr('Standard View (Tournament Summary)')}`, title: tr('Standard View: Shows the sum of each tournament for optimal visibility') },
          { value: 'expanded', label: `📑 ${tr('Expanded View (All Periods)')}`, title: tr('Expanded View: Expands to the sides showing all {slots} individual periods', { slots }) },
        ]}
        value={view.view}
        link={(v) => ({ href: href(view, { view: v }) })}
      />
    </div>
  );
}

function Table({ data, view, rows, mine, ownRow, children }: { data: LeaderboardData; view: CommunityView; rows: CommunityRow[]; mine: string | null; ownRow: RowRef; children?: ReactNode }) {
  const columns = data.categories.flatMap((c) => c.columns);
  const sheetOrder = columns.map((c) => c.id);
  const standard = view.view === 'standard';
  const count = data.counting_events;
  const wcName = data.info.wc;

  return (
    <Panel label={tr('Community leaderboard')} size={standard ? 'full' : 'screen'}>
      <ScrollTable label={tr('Community leaderboard')}>
        <table className="leaderboard-table comm-table">
          <caption className="visually-hidden">{tr("Community leaderboard: each player's points by tournament category")}</caption>
          <thead>
            <tr className="super-header">
              <th colSpan={5} className="comm-super-left">
                {tr('Leaderboard Standings')}
              </th>
              {standard ? (
                <th colSpan={data.summary.length}>{tr('Tournament Categories (Sum of Events)')}</th>
              ) : (
                data.categories.map((c) => (
                  <th key={c.category} colSpan={c.columns.length}>
                    {c.category}
                  </th>
                ))
              )}
            </tr>
            <tr className="col-header">
              <th className="col-pinned comm-pinned-rank">#</th>
              <th className="col-pinned comm-pinned-name text-left">{tr('Competitor')}</th>
              <th>{tr('Title')}</th>
              <th>{tr('Total Pts')}</th>
              <th>{tr('Tourneys')}</th>
              {standard
                ? data.summary.map((t) => (
                    <th key={t.id}>
                      {t.short}
                      <ColumnNote note={summaryTitle(t)} />
                    </th>
                  ))
                : columns.map((c) => (
                    <th key={c.id}>
                      {c.short}
                      <ColumnNote note={columnTitle(c)} />
                    </th>
                  ))}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td colSpan={25} className="comm-empty"><Tr text={'No competitors found matching "<1>{search}</1>".'} parts={[(words) => <strong>{words}</strong>]} values={{ search: view.search }} /></td>
              </tr>
            ) : (
              rows.map((r) => {
                const counting = countingColumns(r.scores, sheetOrder, count);
                const sums = tournamentSums(r.scores, data.summary, counting);
                const mark = titleMark(r, wcName);
                const own = r.name.toLowerCase() === mine?.toLowerCase();
                return (
                  <tr key={r.name} ref={own ? ownRow : undefined} className={own ? 'row-chosen jump-highlight' : undefined}>
                    <td className={isTopThree(r.rank) ? 'col-pinned comm-pinned-rank rank-col top-3-rank' : 'col-pinned comm-pinned-rank rank-col'}>{rank(r.rank)}</td>
                    <td className="col-pinned comm-pinned-name text-left">
                      <Flag country={r.country} />{' '}
                      <PlayerLink name={r.name} />
                    </td>
                    <td>
                      {mark === null ? <span className="comm-dash">-</span> : <TitleBadge title={{ code: mark }} />}
                    </td>
                    <td>
                      <span className="points-total">{whole(r.points)}</span>
                    </td>
                    <td className="comm-muted">{r.events}</td>
                    {standard
                      ? data.summary.map((t) => {
                          const s = sums[t.id];
                          const tip = s
                            ? tr(s.counting ? '{name} Sum: {points} pts (contributes to Top-{count} total)' : '{name} Sum: {points} pts (dropped beyond Top-{count})', { name: t.name, points: whole(s.sum), count })
                            : '';
                          return (
                            <td key={t.id}>
                              <Score value={s?.sum} counting={s?.counting ?? false} tip={tip} />
                            </td>
                          );
                        })
                      : columns.map((c) => {
                          const v = r.scores[c.id];
                          const on = counting.includes(c.id);
                          const tip =
                            v === undefined
                              ? ''
                              : on
                                ? tr('Counts toward Top-{count} total: {points} pts in {name}', { count, points: whole(v), name: c.name })
                                : tr('Dropped (beyond Top-{count}): {points} pts in {name}', { count, points: whole(v), name: c.name });
                          return (
                            <td key={c.id}>
                              <Score value={v} counting={on} tip={tip} />
                            </td>
                          );
                        })}
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </ScrollTable>
      {children}
    </Panel>
  );
}

/** CommunityPage renders the edition, view, search and page named in the address, from the current run. */
export default function CommunityPage({ apiUrl }: { apiUrl: string }) {
  const [view, setView] = useState(() => parseCommunityView(new URLSearchParams(window.location.search)));
  const state = useLoad(String(view.edition), async () => {
    const [editions, run] = await Promise.all([communityEditions(apiUrl), currentRun(apiUrl)]);
    const edition = editionToShow(view.edition, editions);
    if (edition === null) throw new Error(tr('no community edition is shown'));
    return { board: await communityLeaderboard(apiUrl, run.run_id, edition), editions };
  });

  const me = useMyPlayer(apiUrl);
  const own = useOwnRow();
  const [sought, setSought] = useState(false);

  if (state.kind !== 'ready') return <Waiting load={state} what="the community leaderboard" />;

  const data = state.data.board;
  const found = view.search ? data.rows.filter((r) => matchesSearch(r.name, view.search)) : data.rows;
  const { rows: shown, page, pages: total } = pageOf(found, view.page, view.perPage);
  const myPage = me === null ? null : pageHolding(data.rows, me, view.perPage);
  const findMe = () => {
    setSought(true);
    if (myPage === null) return;
    const q = new URLSearchParams(window.location.search);
    q.delete('q');
    q.set('page', String(myPage));
    window.history.replaceState(null, '', `?${q}`);
    setView({ ...view, search: '', page: myPage });
    own.find();
  };
  const onPage = { ...view, page, edition: data.edition };

  return (
    <>
      <PageHeader title={tr('Community Standard Leaderboard')} subtitle={data.info.title || data.info.name} />
      <Panels>
        <Hero data={data} editions={state.data.editions} view={onPage} />
        <Explainers data={data} />
        <Controls
          view={onPage}
          slots={editionFacts(data).slots}
          names={data.rows.map((r) => ({ name: r.name, country: r.country }))}
          findMe={<FindMe player={me} onFind={findMe} note={sought && myPage === null ? tr('You are not in this edition.') : undefined} />}
        />
        <Inset form="figures">
          <div>
            <Tr
              text="Showing <1>{shown}</1> of <2>{total}</2> competitors"
              parts={[(words) => <strong className="comm-count-shown">{words}</strong>, (words) => <strong className="comm-count-total">{words}</strong>]}
              values={{ shown: shown.length, total: found.length }}
            />
            {view.search && <span className="comm-count-filter">{' '}{tr('(filtered by "{search}")', { search: view.search })}</span>}
          </div>
          <div className="comm-results-mode"><Tr text="Mode: <1>{mode}</1>" parts={[(words) => <strong className="comm-mode">{words}</strong>]} values={{ mode: view.view === 'standard'
                ? tr('Tournament Sums ({count} Tournaments)', { count: editionFacts(data).tournaments })
                : tr('All {count} Period Columns', { count: editionFacts(data).slots }) }} /></div>
        </Inset>
        <Table data={data} view={onPage} rows={shown} mine={sought ? me : null} ownRow={own.row}>
          {total > 1 && (
            <Pager
              page={page}
              pages={total}
              total={{ count: found.length, noun: 'competitors' }}
              link={(p) => ({ href: href(onPage, { page: p }) })}
              go={(p) => window.location.assign(href(onPage, { page: p }))}
            />
          )}
        </Table>
      </Panels>
    </>
  );
}
