/** The forms of a blitz edition's rounds: recording a match's result, and replacing a knockout player. */
import { useState, type FormEvent } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { seededName } from '@ttac/shared/blitz';
import { type AdminBlitzEdition, type BlitzEntrantIds } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { emptyGameForm, gameRecordFrom, type GameForm } from '@ttac/shared/game-form';
import { entrantToAdd, wildcardChoices, type PersonChoice } from '../lib/person-form';
import { clockIn, type Region } from '../lib/zones';
import { refused, type Outcome } from '../lib/outcome';
import { gameChoices, rulingChoices, rulingLabel, type AdminBlitzMatch, type AdminBlitzRound } from '../lib/blitz-rounds';
import Notice from './Notice';
import PickBox from './PickBox';
import usePeopleSearch from './usePeopleSearch';
import ZonePick from './ZonePick';
import GameCodeField from '@ttac/shared/GameCodeField';
import GameSeatFields from '@ttac/shared/GameSeatFields';
import { type Edition } from './BlitzEditionProps';

/** formFromGame fills the game form from game number of a match, its finish on the clocks of zone, for a correction; else, for a game not yet recorded, the empty form in zone, today on its clocks. */
function formFromGame(m: AdminBlitzMatch, number: number, zone: string, regions: readonly Region[]): GameForm {
  const g = m.games.find((x) => x.number === number)?.game;
  if (g === undefined) return emptyGameForm(clockIn(regions, zone, new Date().toISOString()).day, zone);
  const { day, clock } = clockIn(regions, zone, g.finished_at);
  return {
    share_code: g.share_code,
    a_culture: String(g.a_culture),
    a_outcome: g.a_outcome,
    a_turn: g.a_turn,
    b_culture: String(g.b_culture),
    b_outcome: g.b_outcome,
    b_turn: g.b_turn,
    finished_on: day,
    finished_time: clock,
    zone,
  };
}

type ResultFormProps = {
  at: Edition;
  round: AdminBlitzRound;
  match: AdminBlitzMatch;
  /** start is the game the form opens on; else the match's next game, or its last once its games decide it. */
  start?: number;
  nameOf: (id: number) => string;
  regions: readonly Region[];
  /** zone is the time zone the form starts in; onZone is told the one a game was saved in. */
  zone: string;
  onZone: (zone: string) => void;
  onDone: (message: string) => Promise<void>;
  onCancel: () => void;
};

/** ResultForm records a match's result: a game played (which one in a best of 3; share code, each player's outcome, culture and turn, when it finished and in which time zone), or the organisers' ruling with its reason. A refusal shows in the form. */
export function ResultForm({ at, round, match, start, nameOf, regions, zone, onZone, onDone, onCancel }: ResultFormProps) {
  const [refusal, setRefusal] = useState<Outcome | null>(null);
  const [kind, setKind] = useState<'game' | 'ruling'>(match.ruling !== '' ? 'ruling' : 'game');
  const numbers = gameChoices(match);
  const [number, setNumber] = useState(start ?? numbers[numbers.length - 1]);
  const [game, setGame] = useState<GameForm>(() => formFromGame(match, number, zone, regions));
  const pickGame = (n: number) => {
    setNumber(n);
    setGame(formFromGame(match, n, zone, regions));
  };
  const choices = rulingChoices(round.kind);
  const [ruling, setRuling] = useState({ result: match.result !== null && choices.includes(match.result) ? match.result : 'a', reason: match.ruling });
  const a = nameOf(match.a);
  const b = nameOf(match.b as number);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (kind === 'game') {
      const r = gameRecordFrom(game);
      if (!r.ok) {
        setRefusal(refused(r.message, ''));
        return;
      }
      const res = await req.send(req.recordBlitzGame(at.slug, at.edition, round.id, match.id, number, r.body));
      if (!res.ok) {
        setRefusal(refused(res.message, ''));
        return;
      }
      onZone(r.body.zone);
      await onDone(`${a} v ${b}${match.best_of === 3 ? `, game ${number},` : ''} recorded.`);
      return;
    }
    if (ruling.reason.trim() === '') {
      setRefusal(refused('A ruling needs a reason.', ''));
      return;
    }
    const res = await req.send(req.recordBlitzRuling(at.slug, at.edition, round.id, match.id, ruling));
    if (res.ok) await onDone(`${a} v ${b} ruled.`);
    else setRefusal(refused(res.message, ''));
  };
  const side = (who: 'a' | 'b', name: string) => (
    <div className="result-row">
      <GameSeatFields form={game} who={who} name={name} onChange={setGame} />
    </div>
  );
  return (
    <form className="result-form" onSubmit={(e) => void submit(e)}>
      <h3>
        Result of {a} v {b}
      </h3>
      <div className="result-row">
        <label className="setting-inline">
          <input type="radio" name="kind" checked={kind === 'game'} onChange={() => setKind('game')} />
          A played game
        </label>
        <label className="setting-inline">
          <input type="radio" name="kind" checked={kind === 'ruling'} onChange={() => setKind('ruling')} />
          A ruling
        </label>
      </div>
      {kind === 'game' && (
        <>
          {numbers.length > 1 && (
            <div className="format-bar round-view">
              <Segmented<number> label="Game" prefix="Game:" options={numbers.map((n) => ({ value: n, label: String(n) }))} value={number} onChange={pickGame} />
            </div>
          )}
          <div className="result-row">
            <GameCodeField label="Share code, if any" value={game.share_code} onChange={(share_code) => setGame({ ...game, share_code })} />
          </div>
          <div className="result-row">
            <label>
              Finished on
              <input className="input-antique" type="date" value={game.finished_on} onChange={(e) => setGame({ ...game, finished_on: e.target.value })} />
            </label>
            <label>
              Time
              <input className="input-antique" type="time" value={game.finished_time} onChange={(e) => setGame({ ...game, finished_time: e.target.value })} />
            </label>
            <ZonePick label="Time zone" regions={regions} value={game.zone} onChange={(z) => setGame({ ...game, zone: z })} />
          </div>
          {side('a', a)}
          {side('b', b)}
        </>
      )}
      {kind === 'ruling' && (
        <>
          <fieldset className="ruling-choices">
            <legend>Ruling</legend>
            {choices.map((c) => (
              <label key={c} className="setting-inline">
                <input type="radio" name={`ruling-${match.id}`} checked={ruling.result === c} onChange={() => setRuling({ ...ruling, result: c })} />
                {rulingLabel(c, seededName(a, match.a_seed), seededName(b, match.b_seed), match.games.length > 0)}
              </label>
            ))}
          </fieldset>
          <div className="result-row">
            <label>
              Reason
              <input className="input-antique" value={ruling.reason} maxLength={1000} onChange={(e) => setRuling({ ...ruling, reason: e.target.value })} />
            </label>
          </div>
        </>
      )}
      <Notice outcome={refusal} onClose={() => setRefusal(null)} />
      <div className="result-row">
        <button type="submit" className="btn-antique">
          Save
        </button>
        <button type="button" className="btn-antique" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

type ReplaceFormProps = {
  at: Edition;
  round: AdminBlitzRound;
  match: AdminBlitzMatch;
  /** out is the player who dropped, whose slot and seed the replacement takes. */
  out: number;
  ed: AdminBlitzEdition;
  nameOf: (id: number) => string;
  onDone: (message: string) => Promise<void>;
  onCancel: () => void;
};

/** ReplaceForm puts someone in the place of a knockout player who dropped: the round's reserve, the best Swiss seed not in it, or a wildcard: an entrant not in the round, or anyone else, entered on the spot. A refusal shows in the form. */
export function ReplaceForm({ at, round, match, out, ed, nameOf, onDone, onCancel }: ReplaceFormProps) {
  const reserve = round.reserve;
  const [how, setHow] = useState<'reserve' | 'wildcard'>(reserve !== null ? 'reserve' : 'wildcard');
  const [typed, setTyped] = useState('');
  const [picked, setPicked] = useState<PersonChoice | null>(null);
  const [refusal, setRefusal] = useState<Outcome | null>(null);
  const found = usePeopleSearch(req.blitzCandidates(at.slug, at.edition), typed, picked !== null, ed);
  const inRound = new Set(round.matches.flatMap((m) => (m.b === null ? [m.a] : [m.a, m.b])));
  const outsiders = ed.entrants.filter((e) => e.status === 'active' && !inRound.has(e.id)).map((e) => ({ id: e.id, name: e.name }));
  const entered = ed.entrants.flatMap((e) => [e.name, e.player]).filter((n) => n !== '');
  const choices = picked === null ? wildcardChoices(outsiders, found, typed, entered) : [];
  const seed = match.a === out ? match.a_seed : match.b_seed;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    let id: number | null = how === 'reserve' ? reserve : null;
    if (how === 'wildcard' && picked !== null) {
      if (picked.key.startsWith('entrant ')) id = Number(picked.key.slice('entrant '.length));
      else {
        const added = await req.send<BlitzEntrantIds>(req.addBlitzEntrants(at.slug, at.edition, [entrantToAdd(picked.fill)]));
        if (!added.ok) {
          setRefusal(refused(added.message, ''));
          return;
        }
        id = added.data.ids[0];
      }
    }
    if (id === null) return;
    const name = how === 'reserve' ? nameOf(id) : (picked?.fill.name ?? nameOf(id));
    const res = await req.send(req.replaceBlitzPlayer(at.slug, at.edition, round.id, match.id, { out, in: id }));
    if (res.ok) await onDone(`${name} takes ${nameOf(out)}'s place.`);
    else setRefusal(refused(res.message, ''));
  };
  return (
    <form className="result-form" onSubmit={(e) => void submit(e)}>
      <h3>Replace {nameOf(out)}, who dropped</h3>
      <p className="muted">The replacement takes their slot{seed === null ? '' : ` and seed (${seed})`}.</p>
      <div className="result-row">
        <label className="setting-inline">
          <input type="radio" name="how" checked={how === 'reserve'} disabled={reserve === null} onChange={() => setHow('reserve')} />
          {reserve === null ? 'No seed left' : `The next highest seed: ${nameOf(reserve)}`}
        </label>
        <label className="setting-inline">
          <input type="radio" name="how" checked={how === 'wildcard'} onChange={() => setHow('wildcard')} />A wildcard
        </label>
      </div>
      {how === 'wildcard' && (
        <div className="result-row">
          <PickBox
            label="Wildcard"
            text={typed}
            placeholder="Type a name"
            options={choices.map((c) => ({ key: c.key, label: c.label, detail: c.detail, disabled: c.disabled }))}
            onText={(text) => {
              setTyped(text);
              setPicked(null);
            }}
            onPick={(o) => {
              const c = choices.find((x) => x.key === o.key);
              if (c === undefined) return;
              setPicked(c);
              setTyped(c.fill.name);
            }}
          />
          {picked !== null && <span className="muted pick-note">{picked.detail}</span>}
        </div>
      )}
      <Notice outcome={refusal} onClose={() => setRefusal(null)} />
      <div className="result-row">
        <button type="submit" className="btn-antique" disabled={how === 'wildcard' && picked === null}>
          Replace
        </button>
        <button type="button" className="btn-antique" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}
