/** A tournament's Format & Regulations, as DANeo's series pages show it: bullets, and how its games are rated. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import type { RegulationsBox } from '../lib/catalogue-view';
import Panel from './Panel';

/** RegulationsPanel shows the bullets, where they come from when that is CGE, and the rating note for a rated tournament. */
export default function RegulationsPanel({ box, rated }: { box: RegulationsBox; rated: boolean }) {
  const source = box.source;
  return (
    <Panel id="regulations" icon="📜" title={tr('Format & Regulations')}>
      <ul className="rules-list">
        {box.lines.map((line, i) => (
          <li key={`${i} ${line}`}>{line}</li>
        ))}
      </ul>
      {source !== null && (
        <p className="rules-source"><Tr text="From <1>{name} on CGE ↗</1>" parts={[(words) => <a href={source.url} target="_blank" rel="noopener noreferrer" className="cge-link">{words}</a>]} values={{ name: source.name }} /></p>
      )}
      {rated && (
        <div className="rules-note"><Tr text="<1>Rating Integration:</1> Matches played in this circuit are parsed with match integrity validation and automatically update player Glicko-2 parameters according to their multiplayer weighting rules." parts={[(words) => <strong>{words}</strong>]} /></div>
      )}
    </Panel>
  );
}
