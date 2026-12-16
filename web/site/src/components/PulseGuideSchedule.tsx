/** The Pulse guide's line about the season now running: its slot interval, speed, card set and rules; nothing between seasons. */
import { useEffect, useState } from 'react';
import { cardSetName, fetchPulseState, rulesName, speedName, type PulseState } from '../lib/pulse';

interface Props {
  apiUrl: string;
}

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
  if (!season) return null;

  const speed = speedName(season.speed);
  const cardSet = cardSetName(season.card_set);
  const rules = rulesName(season.rules);
  const intervalText =
    season.slot_interval_minutes === 60
      ? 'every hour'
      : `every ${season.slot_interval_minutes} minutes`;

  return (
    <p>
      This season, <strong>{season.name}</strong>, launches games <strong>{intervalText}</strong> ({speed} · {cardSet} · {rules}).
    </p>
  );
}
