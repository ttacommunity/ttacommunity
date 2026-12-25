/** Options & filters drawer for the model calibration page: the evaluation mode and which engines' and reset modes' curves are drawn. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import ToggleGroup from '@ttac/shared/ToggleGroup';
import type { EvalMode, Family, Reset } from '../lib/analysis';
import { OptionsPanel, OptionsSection } from './SideDrawer';

const MODE_OPTIONS: Option<EvalMode>[] = [
  { value: 'standard', label: tr('Standard'), tooltip: tr('Standard match-time in-sample evaluation') },
  { value: 'walk_forward', label: tr('Walk-Forward'), tooltip: tr('Strict out-of-sample monthly freeze testing') },
];

const ENGINE_OPTIONS: Option<Family>[] = [
  { value: 'glicko2_daneo', label: '👑 GlickoD' },
  { value: 'glicko2_std', label: 'G2 Std' },
];

const RESET_OPTIONS: Option<Reset>[] = [
  { value: 'continuous', label: tr('Continuous') },
  { value: 'softer', label: tr('Season Reset') },
];

interface Props {
  mode: EvalMode;
  engines: ReadonlySet<Family>;
  resets: ReadonlySet<Reset>;
  /** How many curves the choices draw. */
  curves: number;
  setMode: (mode: EvalMode) => void;
  setEngines: (engines: Set<Family>) => void;
  setResets: (resets: Set<Reset>) => void;
  onReset: () => void;
  onClose: () => void;
}

/** CalibrationOptionsDrawer chooses what the calibration chart and table compare. */
export default function CalibrationOptionsDrawer({ mode, engines, resets, curves, setMode, setEngines, setResets, onReset, onClose }: Props) {
  return (
    <OptionsPanel
      label={tr('Calibration options')}
      onClose={onClose}
      reset={onReset}
      summary={
        <><Tr text="Active Curves: <1>{curves}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ curves }} /></>
      }
    >
      <OptionsSection icon="🔮" title={tr('Evaluation Mode')}>
        <Segmented label={tr('Evaluation Mode')} options={MODE_OPTIONS} value={mode} onChange={setMode} />
      </OptionsSection>

      <OptionsSection icon="🏅" title={tr('Rating Engine Family')}>
        <ToggleGroup label={tr('Rating Engine Family')} all={tr('All Engines')} options={ENGINE_OPTIONS} chosen={engines} onChange={setEngines} />
      </OptionsSection>

      <OptionsSection icon="↻" title={tr('Season Reset Mode')}>
        <ToggleGroup label={tr('Season reset mode')} all={tr('All Resets')} options={RESET_OPTIONS} chosen={resets} onChange={setResets} />
      </OptionsSection>
    </OptionsPanel>
  );
}
