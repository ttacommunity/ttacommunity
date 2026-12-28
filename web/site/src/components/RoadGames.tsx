/** A player's games in a tournament: a season's, by stage in the order played, or a ladder's as one climb. */
import { tr } from '@ttac/shared/i18n';
import { counted, ordinal } from '@ttac/shared/numbers';
import { useLayoutEffect, useRef } from 'react';
import { tournamentGameHref } from '../lib/catalogue-view';
import { climbPoints, gamesByStage, type RoadGame } from '../lib/player-road';
import Zoomable from './Zoomable';
import './RoadGames.css';

/** RoadGames lists a season's games under each stage and group, which fold away when there are several. */
export function RoadGames({ slug, games }: { slug: string; games: readonly RoadGame[] }) {
  const stages = gamesByStage(games);
  const list = (inIt: readonly RoadGame[]) => (
    <ol className="bracket-road-steps">
      {inIt.map((g) => (
        <GameCard key={g.id} slug={slug} game={g} />
      ))}
    </ol>
  );
  if (stages.length === 1 && stages[0] !== undefined) return list(stages[0].games);
  return stages.map((s) => (
    <details key={s.name} className="road-stage" open>
      <summary>
        {s.name || tr('Main stage')} · {counted(s.games.length, 'game')}
      </summary>
      {list(s.games)}
    </details>
  ));
}

/** GameCard is one game: when it was, linked to it on the tournament's page, who was at the table, and the player's place. */
function GameCard({ slug, game, rung = '' }: { slug: string; game: RoadGame; rung?: string }) {
  return (
    <li className="bracket-road-step road-game">
      {rung !== '' && <span className="bracket-road-round">{rung}</span>}
      <a className="bracket-road-group" href={tournamentGameHref({ tournament: slug, season: game.season, stage: game.stage, group: game.group, match_id: game.id })}>
        {game.date}
      </a>
      <ol className="bracket-seats">
        {game.seats.map((s, i) => (
          <li key={i} className={s.me ? 'bracket-seat bracket-seat-me' : 'bracket-seat'} title={s.note || undefined}>
            <span className="bracket-name">{s.name}</span>
            <span className="bracket-points">{s.score}</span>
          </li>
        ))}
      </ol>
      <span className="bracket-road-result">{game.place === null ? tr('Being played') : ordinal(game.place)}</span>
    </li>
  );
}

const COLUMN = 180; // px from one card to the next
const RUNG = 56; // px from one rung to the next
const CARD = 230; // px left for the lowest card
const JOIN = { left: 150, right: 180, down: 90 }; // px from a card to where its line to the next starts and ends

/** LadderClimb draws a ladder's games as one climb: the first on the left, the latest on the right, a higher rung higher up. */
export function LadderClimb({ slug, games }: { slug: string; games: readonly RoadGame[] }) {
  const content = useRef<HTMLDivElement>(null);
  const climb = useRef<HTMLOListElement>(null);
  const points = climbPoints(games);
  const width = games.length * COLUMN;
  const height = Math.max(...points.map((p) => p.row)) * RUNG + CARD;
  // Placed on the elements, as the CSP allows no inline styles.
  useLayoutEffect(() => {
    const el = climb.current;
    if (el === null) return;
    Object.assign(el.style, { width: `${width}px`, height: `${height}px` });
    el.querySelectorAll<HTMLElement>('.road-game').forEach((card, i) => {
      const p = points[i];
      if (p !== undefined) Object.assign(card.style, { left: `${p.column * COLUMN}px`, top: `${p.row * RUNG}px` });
    });
  });
  return (
    <Zoomable label={tr('Zoom the ladder')} least={0.05} content={content} drawn={`${slug} ${games.length}`}>
      <div className="climb-box">
        <svg className="climb-line" width={width} height={height} aria-hidden="true">
          {points.slice(1).map((p, i) => (
            <line key={i} x1={i * COLUMN + JOIN.left} y1={(points[i]?.row ?? 0) * RUNG + JOIN.down} x2={i * COLUMN + JOIN.right} y2={p.row * RUNG + JOIN.down} />
          ))}
        </svg>
        <ol className="climb" ref={climb}>
          {games.map((g) => (
            <GameCard key={g.id} slug={slug} game={g} rung={g.group} />
          ))}
        </ol>
      </div>
    </Zoomable>
  );
}
