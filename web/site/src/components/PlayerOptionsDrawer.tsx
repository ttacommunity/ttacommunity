/** Top-level player profile options drawer: track, reset mode, engine, and trajectory chart controls. */
import { tr } from '@ttac/shared/i18n';
import { OptionsDivider, OptionsPanel, OptionsSection } from './SideDrawer';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import ToggleGroup from '@ttac/shared/ToggleGroup';
import type { Engine, ResetMode, Track } from '../lib/leaderboard-view';
import type { Link } from '../lib/navigate';
import type { ChartCurve, ChartMedals, ChartMode, ChartOptionsState, ChartScale, ChartTiers, PlayerView } from '../lib/player-view';
import { pulseSeasonOptionLabel, type PulseSeasonInfo } from '../lib/pulse';

export interface PlayerOptionsDrawerProps {
  view: PlayerView;
  linkTo: (next: PlayerView) => Link;
  chart: ChartOptionsState;
  setScale: (s: ChartScale) => void;
  setTiers: (t: ChartTiers) => void;
  setMedals: (m: ChartMedals) => void;
  setMode: (m: ChartMode) => void;
  setCurve: (c: ChartCurve) => void;
  /** Chooses the chart's engines; an empty choice is ignored. */
  setEngines: (engines: Set<string>) => void;
  pulseSeasons?: readonly PulseSeasonInfo[];
  pulseSeason?: string;
  setPulseSeason?: (slug: string) => void;
  onReset: () => void;
  onClose: () => void;
}

const CHART_ENGINE_OPTIONS: Option<string>[] = [
  { value: 'glicko2_daneo', label: '👑 GlickoD', title: tr("DANeo's multiplayer-weighted Glicko-2 baseline") },
  { value: 'glicko2_std', label: 'Glicko-2 Standard', title: tr('Standard Glicko-2 model (unselected by default)') },
];

const TRACK_OPTIONS: Option<Track>[] = [
  { value: 'community', label: tr('Standard'), tooltip: tr('Classical asynchronous community tournaments') },
  { value: 'superblitz', label: tr('SuperBlitz'), tooltip: tr('Exclusive SuperBlitz tournament ratings') },
  { value: 'community_superblitz', label: 'Standard + SB', tooltip: tr('Standard tournaments with SuperBlitz included') },
  { value: 'pulse', label: tr('Pulse'), tooltip: tr('TTA Pulse real-time blitz queue ratings') },
];

const RESET_OPTIONS: Option<ResetMode>[] = [
  { value: 'continuous', label: tr('Continuous (Career)'), tooltip: tr('Uninterrupted career rating trajectory across all tournament history') },
  { value: 'softer', label: tr('Season Reset'), tooltip: tr('Gentle annual reset balancing career achievement with current season form') },
];

const ENGINE_OPTIONS: Option<Engine>[] = [
  { value: 'glicko2_daneo', label: 'GlickoD', tooltip: tr("DANeo's multiplayer-weighted Glicko-2 model") },
  { value: 'glicko2_std', label: 'Glicko-2 Standard', tooltip: tr('Standard Glicko-2 model') },
];

const SCALE_OPTIONS: Option<ChartScale>[] = [
  {
    value: 'perspective',
    label: tr('Perspective (Φ²)'),
    tooltip: tr('Recency acceleration (Φ² ≈ 2.618): recent year receives largest share (~40%), earlier years smoothly condensed.'),
  },
  {
    value: 'linear',
    label: tr('Linear'),
    tooltip: tr('Uniform chronological time scale: equal horizontal width per month across all years.'),
  },
];

const TIERS_OPTIONS: Option<ChartTiers>[] = [
  { value: 'on', label: tr('On'), tooltip: tr('Show ambient rating tier bands and threshold markers') },
  { value: 'off', label: tr('Off'), tooltip: tr('Hide background tier bands') },
];

const MEDALS_OPTIONS: Option<ChartMedals>[] = [
  { value: 'on', label: tr('On'), tooltip: tr('Mark each tournament medal on the rating line') },
  { value: 'off', label: tr('Off'), tooltip: tr('Hide the medals') },
];

const MODE_OPTIONS: Option<ChartMode>[] = [
  { value: 'continuous', label: tr('Continuous'), tooltip: tr('Continuous rating development across season boundaries') },
  { value: 'softer', label: tr('Season Reset'), tooltip: tr('Ratings calculated with seasonal rating resets') },
  { value: 'all', label: tr('All Modes'), tooltip: tr('Show both continuous and season-reset curves together') },
];

const CURVE_OPTIONS: Option<ChartCurve>[] = [
  { value: 'expected', label: tr('Expected Mean (E = R)'), tooltip: tr('Display expected rating mean (E = R)') },
  { value: 'conservative', label: tr('Conservative (C = μ − 3σ)'), tooltip: tr('Display conservative rating lower bound (C = μ − 3σ)') },
  { value: 'all', label: tr('All Curves'), tooltip: tr('Show both expected mean and conservative curves together') },
];

/** Renders the scrolling profile options sidebar (bottom sheet on mobile). */
export default function PlayerOptionsDrawer({
  view,
  linkTo,
  chart,
  setScale,
  setTiers,
  setMedals,
  setMode,
  setCurve,
  setEngines,
  pulseSeasons,
  pulseSeason,
  setPulseSeason,
  onReset,
  onClose,
}: PlayerOptionsDrawerProps) {
  const track = view.ranking ?? 'community';
  const nowMs = Date.now();

  return (
    <OptionsPanel label={tr('Profile options and filters')} onClose={onClose} reset={onReset}>
      <OptionsSection title={tr('Track')} tip={tr('Choose which tournament rating pipeline to display across the profile')}>
        <Segmented label={tr('Track')} options={TRACK_OPTIONS} value={track} link={(ranking) => linkTo({ ...view, ranking, matchPage: 1 })} />
      </OptionsSection>

      {track === 'pulse' && pulseSeasons && pulseSeasons.length > 0 && setPulseSeason && (
        <OptionsSection title={tr('Pulse Season')} tip={tr('Show all-time Pulse statistics across every season, or filter the profile to a single season')}>
          <select
            className="input-antique options-season-select"
            aria-label={tr('Pulse Season')}
            value={pulseSeason ?? 'all'}
            onChange={(e) => setPulseSeason(e.target.value)}
          >
            <option value="all">{tr('All seasons')}</option>
            {pulseSeasons.map((s) => (
              <option key={s.slug} value={s.slug}>
                {pulseSeasonOptionLabel(s, nowMs)}
              </option>
            ))}
          </select>
        </OptionsSection>
      )}

      <OptionsSection title={tr('Reset Mode')} tip={tr('Continuous career ratings or gentle annual season resets')}>
        <Segmented label={tr('Reset Mode')} options={RESET_OPTIONS} value={view.reset} link={(reset) => linkTo({ ...view, reset, matchPage: 1 })} />
      </OptionsSection>

      <OptionsSection title={tr('Rating Engine')} tip={tr('Model used for career summary, format cards, and game deltas')}>
        <Segmented label={tr('Engine')} options={ENGINE_OPTIONS} value={view.engine} link={(engine) => linkTo({ ...view, engine, matchPage: 1 })} />
      </OptionsSection>

      <OptionsDivider>{tr('Trajectory Chart')}</OptionsDivider>

      <OptionsSection title={tr('Chart Models')} tip={tr('Toggle individual models on the chart. GlickoD is the multiplayer-weighted baseline; Standard is unselected by default.')}>
        <ToggleGroup label={tr('Chart Models')} options={CHART_ENGINE_OPTIONS} chosen={chart.engines} onChange={setEngines} />
      </OptionsSection>

      <OptionsSection title={tr('Time Scale')} tip={tr('Perspective scale expands recent history with power-law recency acceleration, while Linear shows uniform spacing.')}>
        <Segmented label={tr('Scale')} options={SCALE_OPTIONS} value={chart.scale} onChange={setScale} />
      </OptionsSection>

      <OptionsSection title={tr('Competitive Rating Tiers')} tip={tr('Ambient horizontal bands and dashed threshold markers indicating competitive rating tiers (Bronze to Supreme Grandmaster).')}>
        <Segmented label={tr('Tiers')} options={TIERS_OPTIONS} value={chart.tiers} onChange={setTiers} />
      </OptionsSection>

      <OptionsSection title={tr('Medals')} tip={tr('Each podium finish in a tournament, on the day it finished. Point at one, or tap it, for the tournament and the rank at the time.')}>
        <Segmented label={tr('Medals')} options={MEDALS_OPTIONS} value={chart.medals} onChange={setMedals} />
      </OptionsSection>

      <OptionsSection title={tr('Chart Reset Mode')} tip={tr('Continuous career trajectory across all seasons, annual season reset rating recalculation, or all modes.')}>
        <Segmented label={tr('Mode')} options={MODE_OPTIONS} value={chart.mode} onChange={setMode} />
      </OptionsSection>

      <OptionsSection title={tr('Rating Estimate Curves')} tip={tr('Expected rating mean (E = R), conservative 99.7% lower bound (C = μ − 3σ), or all curves.')}>
        <Segmented label={tr('Curve')} options={CURVE_OPTIONS} value={chart.curve} onChange={setCurve} />
      </OptionsSection>
    </OptionsPanel>
  );
}
