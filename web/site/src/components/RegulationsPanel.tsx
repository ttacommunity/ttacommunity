/** A tournament's Format & Regulations, as DANeo's series pages show it: admin's text or CGE's bullets, a link to the tournaments FAQ, and how its games are rated. */
import { tr } from '@ttac/shared/i18n';
import Markdown from '@ttac/shared/Markdown';
import Tr from '@ttac/shared/Tr';
import type { RulesOnPage } from '../lib/tournament-faq';
import Panel from './Panel';

/** RegulationsPanel shows admin's text, or the bullets and where they come from when that is CGE; the FAQ's link, for the rules every tournament shares; and the rating note for a rated tournament. */
export default function RegulationsPanel({ rules, rated }: { rules: NonNullable<RulesOnPage>; rated: boolean }) {
  const { box, faq } = rules;
  const source = 'source' in box ? box.source : null;
  return (
    <Panel id="regulations" icon="📜" title={tr('Format & Regulations')} holds={'markdown' in box ? 'text' : undefined}>
      {'markdown' in box ? (
        <Markdown text={box.markdown} />
      ) : (
        <ul className="rules-list">
          {box.lines.map((line, i) => (
            <li key={`${i} ${line}`}>{line}</li>
          ))}
        </ul>
      )}
      {source !== null && (
        <p className="rules-source"><Tr text="From <1>{name} on CGE ↗</1>" parts={[(words) => <a href={source.url} target="_blank" rel="noopener noreferrer" className="cge-link">{words}</a>]} values={{ name: source.name }} /></p>
      )}
      {faq !== null && (
        <p><Tr text="These rules are also in the <1>tournaments FAQ</1>, beside the rules every tournament shares." parts={[(words) => <a href={faq}>{words}</a>]} /></p>
      )}
      {rated && <RatingNote />}
    </Panel>
  );
}

/** CircuitRulesPanel points a circuit's Format & Regulations at each of its tournaments' rules in the tournaments FAQ, with the rating note. */
export function CircuitRulesPanel({ tournaments }: { tournaments: readonly { name: string; href: string }[] }) {
  return (
    <Panel id="regulations" icon="📜" title={tr('Format & Regulations')} holds="text">
      <p>{tr("Each tournament's full rules are in the tournaments FAQ:")}</p>
      <ul>
        {tournaments.map((t) => (
          <li key={t.href}><a href={t.href}>{t.name}</a></li>
        ))}
      </ul>
      <RatingNote />
    </Panel>
  );
}

function RatingNote() {
  return (
    <div className="rules-note"><Tr text="<1>Rating Integration:</1> Matches played in this circuit are parsed with match integrity validation and automatically update player Glicko-2 parameters according to their multiplayer weighting rules." parts={[(words) => <strong>{words}</strong>]} /></div>
  );
}
