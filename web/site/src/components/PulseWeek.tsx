/** Pulse's week: each hour of each day on the viewer's clock, shaded by how many players start a game in it; a row a day on a wide screen, a column a day on a phone. */
import { tr } from '@ttac/shared/i18n';
import { HOURS, hourLabel, playersLabel, weekdayNames, type WeekGrid } from '../lib/pulse-stats';
import ScrollTable from './ScrollTable';
import './PulseWeek.css';

const hours = Array.from({ length: HOURS }, (_, h) => h);

export default function PulseWeek({ grid }: { grid: WeekGrid }) {
  const days = weekdayNames();
  const cell = (day: number, hour: number, key: number) => {
    const { players, level } = grid[day][hour];
    return (
      <td key={key} className={`pulse-week-cell busy-${level}`}>
        {playersLabel(players)}
      </td>
    );
  };
  return (
    <>
      <div className="pulse-week-wide">
        <ScrollTable label={tr('Players by hour')}>
          <table className="pulse-week pulse-week-across">
            <caption className="visually-hidden">{tr('Average players starting a game, by day and hour')}</caption>
            <thead>
              <tr>
                <td />
                {hours.map((h) => (
                  <th key={h} scope="col">
                    {hourLabel(h).slice(0, 2)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {days.map((name, d) => (
                <tr key={name}>
                  <th scope="row">{name}</th>
                  {hours.map((h) => cell(d, h, h))}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollTable>
      </div>
      <div className="pulse-week-narrow">
        <ScrollTable label={tr('Players by hour')}>
          <table className="pulse-week pulse-week-down">
            <caption className="visually-hidden">{tr('Average players starting a game, by hour and day')}</caption>
            <thead>
              <tr>
                <td />
                {days.map((name) => (
                  <th key={name} scope="col">
                    {name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {hours.map((h) => (
                <tr key={h}>
                  <th scope="row">{hourLabel(h)}</th>
                  {days.map((_, d) => cell(d, h, d))}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollTable>
      </div>
    </>
  );
}
