/** The key to a player's box in a comparison: its lines in the order and colours they are shown, each with what it is. */
import { tr } from '@ttac/shared/i18n';
import Note from '@ttac/shared/Note';
import { ColumnNote } from '@ttac/shared/Tip';
import { beatenNote, placingsNote, rankNote } from '../lib/results';
import { PlacingsKey } from './Placings';
import './ResultsKey.css';

export default function ResultsKey() {
  const lines = [
    { id: 'reached', term: tr('Stage · Group'), text: tr('Furthest reached') },
    { id: 'placings', term: <PlacingsKey />, text: tr('Games finished'), note: placingsNote() },
    { id: 'beaten', term: tr('% beaten'), text: tr('Of opponents'), note: beatenNote() },
    { id: 'rank', term: tr('Rank #'), text: tr('At the time'), note: rankNote() },
  ];
  return (
    <Note>
      <dl className="results-key">
        {lines.map(({ id, term, text, note }) => (
          <div key={id}>
            <dt className={`results-key-${id}`}>{term}</dt>
            <dd>
              {text}
              <ColumnNote note={note} label={tr('About this line')} />
            </dd>
          </div>
        ))}
      </dl>
    </Note>
  );
}
