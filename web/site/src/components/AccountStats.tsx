/** The account page's stats: the signed-in player's own figures from their games in a format, some seen only by them. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState } from 'react';
import { currentRun, player, playerCareer, type Format, type Player, type PlayerCareer } from '@ttac/shared/ratings';
import Inset from '@ttac/shared/Inset';
import Segmented from '@ttac/shared/Segmented';
import { errorText, type Load } from '@ttac/shared/load';
import { fetchMyStats, figuresFor, ratingByYear, statSections, type MyStats } from '../lib/my-stats';
import { formatName } from '../lib/leaderboard-display';
import { DEFAULT_VIEW } from '../lib/leaderboard-view';
import { pageModel, ratingIn } from '../lib/player-view';
import MetricCard, { MetricGrid } from './MetricCard';
import ViewBar, { FormatPick, YearPick } from './ViewBar';
import Waiting from './Waiting';

type Props = { apiUrl: string; linked: boolean; playerName: string };

/**
 * AccountStats asks for the player's figures once for each year chosen, and their public ratings once, and shows them for the
 * format and games chosen, every game of all time in every format at first; the current rating shows under all time only, its rank under the current year too.
 */
export default function AccountStats({ apiUrl, linked, playerName }: Props) {
  const [format, setFormat] = useState<Format>(0);
  const [ratedOnly, setRatedOnly] = useState(false);
  const [year, setYear] = useState<number | null>(null);
  const [years, setYears] = useState<number[]>([]);
  const [load, setLoad] = useState<Load<MyStats | null>>({ kind: 'loading' });
  const [rated, setRated] = useState<Player | null>(null);
  const [peaks, setPeaks] = useState<Partial<Record<Format, PlayerCareer['peak']>>>({});
  const model = pageModel(DEFAULT_VIEW.engine, DEFAULT_VIEW.reset);
  useEffect(() => {
    if (!linked) return;
    let live = true;
    setLoad({ kind: 'loading' });
    fetchMyStats(apiUrl, fetch, year)
      .then((data) => {
        if (!live) return;
        setLoad({ kind: 'ready', data });
        if (data !== null) setYears(data.years);
      })
      .catch((e: unknown) => live && setLoad({ kind: 'error', message: errorText(e) }));
    return () => {
      live = false;
    };
  }, [apiUrl, linked, year]);

  useEffect(() => {
    if (!linked) return;
    let live = true;
    if (playerName !== '') {
      currentRun(apiUrl)
        .then((run) => player(apiUrl, run.run_id, playerName))
        .then((p) => live && setRated(p))
        .catch(() => undefined);
    }
    return () => {
      live = false;
    };
  }, [apiUrl, linked, playerName]);

  // The highest rating comes from the career route, asked once for each format shown.
  useEffect(() => {
    if (rated === null || format in peaks) return;
    let live = true;
    playerCareer(apiUrl, rated.run_id, rated.name, format, model)
      .then((c) => live && setPeaks((p) => ({ ...p, [format]: c.peak })))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [apiUrl, rated, format, peaks, model]);

  if (!linked) {
    return (
      <Inset form="line"><Tr text="Your stats show once your sign-in is linked to your TTA username: ask for it in <1>Sign-in &amp; details</1>." parts={[(words) => <a href="#sign-in">{words}</a>]} /></Inset>
    );
  }
  if (load.kind !== 'ready') return <Waiting load={load} what="your stats" form="inline" />;
  if (load.data === null) return <Inset form="line">{tr('You have no games in the ratings yet.')}</Inset>;
  const shown = figuresFor(load.data, ratedOnly, format);
  const rating = rated === null ? undefined : ratingIn(rated, model, format);
  const sections =
    shown === undefined
      ? []
      : statSections(shown, rating, year === null ? (peaks[format] ?? null) : null, ratingByYear(load.data, format, year), rated?.list ?? null, load.data.month_games.find((g) => g.format === format)?.games);
  return (
    <section id="account-stats">
      <ViewBar>
        <FormatPick value={format} onChange={setFormat} />
        <YearPick years={years} value={year} onChange={setYear} />
        <Segmented
          label={tr('Games')}
          prefix={<span className="view-bar-label">{tr('Games:')}</span>}
          options={[
            { value: 'all', label: tr('All') },
            { value: 'rated', label: tr('Rated only') },
          ]}
          value={ratedOnly ? 'rated' : 'all'}
          onChange={(v) => setRatedOnly(v === 'rated')}
        />
      </ViewBar>
      <p className="account-muted">
        {ratedOnly ? tr('The games the ratings count') : tr('Every game you played, rated or not')}
        {year === null ? '.' : tr(', in {year}.', { year })} {tr('Only you see this tab: your resignations and time-outs are on no public page.')}
      </p>
      {sections.length === 0 && <Inset form="line">{tr('No {format} games.', { format: formatName(format) })}</Inset>}
      {sections.map((s) => (
        <section key={s.title} aria-labelledby={`account-stats-${s.title}`}>
          <h3 id={`account-stats-${s.title}`} className="account-subheading">
            {s.title}
          </h3>
          <MetricGrid>
            {s.cards.map((c) => (
              <MetricCard
                key={c.label}
                label={c.label}
                value={c.value}
                note={c.href === undefined ? c.note : <a href={c.href}>{c.note}</a>}
                tone={c.win ? 'win' : undefined}
              />
            ))}
          </MetricGrid>
          {s.note !== undefined && <p className="account-muted account-note">{s.note}</p>}
        </section>
      ))}
    </section>
  );
}
