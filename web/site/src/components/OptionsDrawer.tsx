/** Upstream's Options & Filters drawer: engine, reset mode, prior, and the status, title and opponent filters. */
import type { TitleCode, YearEntry } from '@ttac/shared/ratings';
import { RESET_MODES, engineName, resetName } from '../lib/leaderboard-display';
import { DEFAULT_VIEW, ENGINES, defaultMinOpps, resetApplies, withRanking, type DeltaWindow, type Engine, type RatingDecimals, type Status, type View } from '../lib/leaderboard-view';
import Segmented from '@ttac/shared/Segmented';
import MinOppsField from './MinOppsField';
import TitleSelect from './TitleSelect';
import { OptionsPanel, OptionsSection } from './SideDrawer';
import type { Link } from '../lib/navigate';
import { TRACKS } from '@ttac/shared/tracks';
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { count } from '@ttac/shared/numbers';

/** A link to a view: a real address, followed in place. */
export type LinkTo = (view: View) => Link;

const engineTips: Record<Engine, string> = {
  glicko2_daneo: 'GlickoD: φ^(N-2) multiplayer decomposition and 15-game emergent prior re-calibration.',
  glicko2_std: 'Standard naive 1v1 pairwise baseline without multiplayer calibration.',
};

/** The CSV downloads of the table as shown, and of every player, with how many rows the first has. */
export interface Downloads {
  shown: string;
  everyone: string;
  count: number;
}

interface Props {
  view: View;
  titles: TitleCode[];
  years: YearEntry[] | null;
  downloads: Downloads | null;
  linkTo: LinkTo;
  go: (view: View) => void;
  onDeltaChange?: (delta: DeltaWindow) => void;
  onDecimalsChange?: (decimals: RatingDecimals) => void;
  onClose: () => void;
}

/** archiveView is where upstream's archive pills go: the year, keeping the model and format, other filters reset. */
function archiveView(view: View, year: number | null): View {
  return { ...DEFAULT_VIEW, ranking: view.ranking, engine: view.engine, reset: view.reset, format: view.format, year, minOpps: defaultMinOpps(year, view.ranking) };
}

/** OptionsDrawer shows every option; choosing one goes to that view at page 1. */
export default function OptionsDrawer({ view, titles, years, downloads, linkTo, go, onDeltaChange, onDecimalsChange, onClose }: Props) {
  const at = (change: Partial<View>) => ({ ...view, ...change, page: 1 });
  const shownReset = resetName(view.reset);

  return (
    <OptionsPanel
      label={tr('Options and filters')}
      onClose={onClose}
      reset={linkTo({ ...DEFAULT_VIEW, format: view.format })}
      summary={
        <>
          <Tr text="Active: <1>{engine}</1> • <2>{mode}</2>" parts={[(c) => <strong>{c}</strong>, (c) => <strong>{c}</strong>]} values={{ engine: engineName(view.engine), mode: shownReset }} />
        </>
      }
    >
      <OptionsSection icon="📅" title={tr('Season Archive')}>
        <div className="archive-pills">
          <a
            {...linkTo(view.year === null ? { ...view, page: 1 } : archiveView(view, null))}
            className={view.year === null ? 'year-pill archive-live active' : 'year-pill archive-live'}
            title={tr('Current live ratings across all competitive tournament history')}
          >
            {tr('Live / All-Time')}
          </a>
          {(years ?? []).map((y, i) => (
            <a
              key={y.year}
              {...linkTo(archiveView(view, y.year))}
              className={view.year === y.year ? 'year-pill archive-year active' : 'year-pill archive-year'}
              title={tr('Historical standings at end of Season {year}', { year: y.year })}
            >
              {y.year}
              {i === 0 ? (
                <span className="year-pill-wc year-pill-current">{String(y.year).slice(-2)}</span>
              ) : (
                y.champion && <span className="year-pill-wc">WC</span>
              )}
            </a>
          ))}
        </div>
      </OptionsSection>

      <OptionsSection icon="🎯" title={tr('Rating Track')}>
        <Segmented
          label={tr('Rating track')}
          stacked
          options={TRACKS.map((t) => ({
            value: t.value,
            label: (
              <>
                <span>{tr(t.name)}</span>
                {t.value === DEFAULT_VIEW.ranking && <span className="status">{tr('Default')}</span>}
              </>
            ),
            tooltip: defaultMinOpps(null, t.value) === 0 ? tr('{track} (sets min opponents to 0)', { track: tr(t.desc) }) : tr(t.desc),
          }))}
          value={view.ranking}
          link={(ranking) => linkTo(withRanking(view, ranking))}
        />
      </OptionsSection>

      <OptionsSection icon="⚡" title={tr('Rating Engine')}>
        <Segmented
          label={tr('Rating engine')}
          stacked
          options={ENGINES.map((e) => ({
            value: e,
            label: (
              <>
                <span>{engineName(e)}</span>
                {e === DEFAULT_VIEW.engine && <span className="status">{tr('Default')}</span>}
              </>
            ),
            tooltip: `${e === DEFAULT_VIEW.engine ? '👑 ' : ''}${tr(engineTips[e])}`,
          }))}
          value={view.engine}
          link={(engine) => linkTo(at({ engine }))}
        />
      </OptionsSection>

      {resetApplies(view.engine) && (
        <OptionsSection icon="⚙️" title={tr('Season Reset Mode')}>
          <Segmented
            label={tr('Season reset mode')}
            options={RESET_MODES.map((m) => ({ value: m.value, label: tr(m.name), tooltip: tr(m.desc) }))}
            value={view.reset}
            link={(reset) => linkTo(at({ reset }))}
          />
        </OptionsSection>
      )}

      <OptionsSection icon="👤" title={tr('Activity Status')} htmlFor="options-status">
        <select
          id="options-status"
          className="input-antique"
          value={view.status}
          onChange={(e) => go(at({ status: e.target.value as Status }))}
        >
          <option value="active">{tr('Active Only (Standard)')}</option>
          <option value="all">{tr('Include Inactive (All)')}</option>
          <option value="inactive">{tr('Inactive Only (Retired)')}</option>
        </select>
      </OptionsSection>

      {view.year === null && (
        <OptionsSection icon="📅" title={tr('Ranked By')} htmlFor="options-live">
          <select
            id="options-live"
            className="input-antique"
            value={view.live ? 'live' : 'list'}
            onChange={(e) => go(at({ live: e.target.value === 'live', delta: view.delta === 'last_update' ? 'none' : view.delta }))}
          >
            <option value="list">{tr('Monthly (official)')}</option>
            <option value="live">{tr('Live (unofficial)')}</option>
          </select>
        </OptionsSection>
      )}

      <OptionsSection icon="🏅" title={tr('Titles Filter')} htmlFor="options-title">
        <TitleSelect id="options-title" titles={titles} value={view.title} onChange={(title) => go(at({ title }))} />
      </OptionsSection>

      <OptionsSection icon="⏱️" title={tr('Rating Deltas')} htmlFor="options-delta">
        <select
          id="options-delta"
          className="input-antique"
          value={view.delta}
          onChange={(e) => {
            const delta = e.target.value as DeltaWindow;
            if (onDeltaChange) onDeltaChange(delta);
            else go(at({ delta }));
          }}
        >
          <option value="none">{tr('Deltas: Off')}</option>
          {view.live && <option value="last_update">{tr('Δ Last Update')}</option>}
          <option value="month">{tr('Δ 1M')}</option>
          <option value="quarter">{tr('Δ 3M')}</option>
          <option value="year">{tr('Δ 1Y')}</option>
        </select>
      </OptionsSection>

      <OptionsSection icon="🔢" title={tr('Rating Decimals')} htmlFor="options-decimals">
        <select
          id="options-decimals"
          className="input-antique"
          value={String(view.decimals)}
          onChange={(e) => {
            const decimals = Number(e.target.value) as RatingDecimals;
            if (onDecimalsChange) onDecimalsChange(decimals);
            else go(at({ decimals }));
          }}
        >
          <option value="0">{tr('Whole numbers')}</option>
          <option value="1">{tr('1 decimal')}</option>
        </select>
      </OptionsSection>

      <OptionsSection icon="⚔️" title={tr('Minimum Opponents')} htmlFor="options-min">
        <MinOppsField id="options-min" value={view.minOpps} onApply={(minOpps) => go(at({ minOpps }))} />
      </OptionsSection>

      {downloads && (
        <OptionsSection icon="📥" title={tr('Tournament Data Export')} aside={tr('CSV FILE')}>
          <a href={downloads.shown} className="btn-antique download" download title={tr('Download current filtered rating table as a CSV file')}>
            <span>📥 {tr('Download currently selected ratings')}</span>
          </a>
          <div className="options-export-note">
            <span>{tr('Includes active filters ({count})', { count: tr(downloads.count === 1 ? '{count} player' : '{count} players', { count: count(downloads.count) }) })}</span>
            {view.status !== 'all' && (
              <a href={downloads.everyone} download title={tr('Download full rating database including inactive players')}>
                {tr('Download all (incl. inactive)')} &raquo;
              </a>
            )}
          </div>
        </OptionsSection>
      )}
    </OptionsPanel>
  );
}
