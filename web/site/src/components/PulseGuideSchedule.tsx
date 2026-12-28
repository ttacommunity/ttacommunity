/** The Pulse guide's line about the season now running: its slot interval, speed, card set and rules; nothing between seasons. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState } from 'react';
import { cardSetName, fetchPulseState, rulesName, seasonSealNotice, speedName, type PulseState } from '../lib/pulse';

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
      ? tr('every hour')
      : tr('every {minutes} minutes', { minutes: season.slot_interval_minutes });

  const sealNotice = seasonSealNotice(season);

  return (
    <>
      <p><Tr text="This season, <1>{name}</1>, launches games <2>{interval}</2> ({speed} · {cards} · {rules})." parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]} values={{ name: season.name, interval: intervalText, speed, cards: cardSet, rules }} /></p>
      {sealNotice && <p>{sealNotice}</p>}
    </>
  );
}
