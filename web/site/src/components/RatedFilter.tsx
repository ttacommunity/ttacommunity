/** Two mixable toggle buttons for rated and unrated games, announced to screen readers when changed. */
import { tr } from '@ttac/shared/i18n';
import { useState } from 'react';
import { ratedFilterStatus, type GameRatingFilter } from '../lib/career';

/** RatedFilter lets the viewer independently toggle rated and unrated games. */
export default function RatedFilter({
  value,
  onChange,
}: {
  value: GameRatingFilter;
  onChange: (next: GameRatingFilter) => void;
}) {
  const [said, setSaid] = useState('');
  const toggle = (key: keyof GameRatingFilter) => {
    const next = { ...value, [key]: !value[key] };
    onChange(next);
    setSaid(ratedFilterStatus(next));
  };

  return (
    <>
      <div className="format-bar-group" role="group" aria-label={tr('Game rating filter')}>
        <button
          type="button"
          className={`format-btn rated-filter-btn ${value.rated ? 'active' : ''}`}
          aria-pressed={value.rated}
          onClick={() => toggle('rated')}
          title={value.rated ? tr('Rated tournament games shown (click to hide)') : tr('Rated tournament games hidden (click to show)')}
        >
          <span aria-hidden="true">🏆</span> {tr('Rated')}
        </button>
        <button
          type="button"
          className={`format-btn rated-filter-btn ${value.unrated ? 'active' : ''}`}
          aria-pressed={value.unrated}
          onClick={() => toggle('unrated')}
          title={value.unrated ? tr('Unrated games shown (click to hide)') : tr('Unrated games hidden (click to show)')}
        >
          <span aria-hidden="true">🌐</span> {tr('Unrated')}
        </button>
      </div>
      <span className="visually-hidden" role="status">
        {said}
      </span>
    </>
  );
}
