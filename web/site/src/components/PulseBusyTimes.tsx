/** The day's busy times on Pulse, on the viewer's clock, the next first: when each is, its spread, and how long until it starts. */
import { tr } from '@ttac/shared/i18n';
import { busyTimes, clockLabel, durationLabel, soonestFirst } from '../lib/pulse-stats';
import MetricCard, { MetricGrid } from './MetricCard';
import Message from './Message';

interface Props {
  /** Average players starting a game in each hour of the viewer's day. */
  profile: number[];
  /** The viewer's minute of the day now. */
  now: number;
}

export default function PulseBusyTimes({ profile, now }: Props) {
  const busy = busyTimes(profile);
  if (busy.length === 0) return <Message form="inline">{tr('No games yet to tell the busy times from.')}</Message>;
  return (
    <MetricGrid>
      {soonestFirst(busy, now).map(({ busy: b, wait }) => {
        return (
          <MetricCard
            key={b.centre}
            label={`${clockLabel(b.centre - b.spread)}–${clockLabel(b.centre + b.spread)}`}
            value={clockLabel(b.centre)}
            tone={wait === 0 ? 'win' : undefined}
            note={`± ${durationLabel(b.spread)} · ${wait === 0 ? tr('on now') : tr('starts in {time}', { time: durationLabel(wait) })}`}
          />
        );
      })}
    </MetricGrid>
  );
}
