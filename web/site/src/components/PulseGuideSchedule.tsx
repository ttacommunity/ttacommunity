/** Renders one concise schedule sentence on /pulse/info/ reflecting the currently active season's settings. */
import { useEffect, useState } from 'react';
import { fetchPulseState, type PulseState } from '../lib/pulse';

interface Props {
  apiUrl: string;
}

const SPEED_LABELS: Record<string, string> = {
  superBlitz: 'Superblitz',
  liveBlitz: 'Live Blitz',
  liveStandard: 'Live Standard',
  liveRelaxed: 'Live Relaxed',
};

const CARD_SET_LABELS: Record<string, string> = {
  mix: 'Random Mix',
  expansion: 'Expansion',
  rebalanced: 'Rebalanced',
  original: 'Original',
};

const RULES_LABELS: Record<string, string> = {
  digital: 'Digital rules',
  boardgame: 'Boardgame rules',
};

export default function PulseGuideSchedule({ apiUrl }: Props) {
  const [state, setState] = useState<PulseState | null>(null);

  useEffect(() => {
    let active = true;
    fetchPulseState(apiUrl)
      .then((s) => {
        if (active) setState(s);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, [apiUrl]);

  const season = state?.active ? state.season : undefined;
  if (!season) {
    return (
      <p>
        During active seasons, games launch on a fixed schedule (default every <strong>30 minutes</strong>, Superblitz ·
        Random Mix · Digital rules) with a <strong>2-minute ready-check</strong> before each slot and an optional sound
        alert in your <a href="/account/#pulse-options">queue options</a>.
      </p>
    );
  }

  const speed = SPEED_LABELS[season.speed] ?? season.speed;
  const cardSet = CARD_SET_LABELS[season.card_set] ?? season.card_set;
  const rules = RULES_LABELS[season.rules] ?? season.rules;
  const intervalText =
    season.slot_interval_minutes === 60
      ? 'every hour'
      : `every ${season.slot_interval_minutes} minutes`;

  return (
    <p>
      In <strong>{season.name}</strong>, games launch <strong>{intervalText}</strong> ({speed} · {cardSet} · {rules}),
      with a <strong>2-minute ready-check</strong> opening 2m 30s before launch and an optional repeating sound alert in
      your <a href="/account/#pulse-options">queue options</a>.
    </p>
  );
}
