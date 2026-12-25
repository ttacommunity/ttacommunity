/** The Nostradamus section: the games (active ones, or past ones too), or one game (?edition=) with the player's place, its standings and its rounds one at a time. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { Fragment, useState } from 'react';
import Note from '@ttac/shared/Note';
import PageHeader from '@ttac/shared/PageHeader';
import { browserStorage } from '@ttac/shared/storage';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { hashTab } from '@ttac/shared/tabs';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { nostradamusEditions, nostradamusGame, type NostradamusGame, type NostradamusQuestion, type NostradamusRound } from '@ttac/shared/ratings';
import { accountHref, seemsSignedIn } from '../lib/account';
import { askToPlay, fetchMyNostradamus, sendAnswers, type MyPlace } from '../lib/nostradamus-me';
import {
  answeredOf,
  choose,
  draftFrom,
  editionParam,
  gameStatus,
  givenFrom,
  joinState,
  nostradamusHref,
  openUntil,
  places,
  pollShare,
  roundLabel,
  roundStage,
  shownGames,
  shownName,
  startingRound,
  timeLeft,
  stakeRange,
  staked,
  tokensShort,
  withStake,
  valuesText,
  type Draft,
} from '../lib/nostradamus';
import { useKeptLoad, useLoad } from './useLoad';
import Panel from './Panel';
import PanelHeader from './PanelHeader';
import Panels from './Panels';
import SignInNote from './SignInNote';
import Waiting from './Waiting';
import './Blitz.css';
import ScrollTable from './ScrollTable';
import { counted } from '@ttac/shared/numbers';

const VIEWS = ['standings', 'rounds'] as const;
const RULES =
  tr("The community's prediction game for the World Championship. Each round, players predict the results before the deadline and may stake tokens on the answers they are surest of: each token on a right answer wins its points, on a wrong one loses them. A round missed scores the lowest of the bots.");

/** NostradamusGamePage shows the game the address names, or the list of games. */
export default function NostradamusGamePage({ apiUrl }: { apiUrl: string }) {
  const [edition] = useState(() => editionParam(window.location.search));
  return edition === null ? <GamesList apiUrl={apiUrl} /> : <GamePage apiUrl={apiUrl} edition={edition} />;
}

/** GamesList lists the games still running, and the past ones too when asked. */
function GamesList({ apiUrl }: { apiUrl: string }) {
  const [past, setPast] = useState(false);
  const editions = useLoad('editions', () => nostradamusEditions(apiUrl));
  const now = new Date();
  return (
    <>
      <PageHeader icon="🔮" title={tr('Nostradamus')} subtitle={RULES} />
      {editions.kind !== 'ready' ? (
        <Waiting load={editions} what="the games" />
      ) : editions.data.editions.length === 0 ? (
        <Panel id="nostradamus-soon" title={tr('Coming soon')}>
          <p className="muted">{tr('The first game opens here with its first round of predictions.')}</p>
        </Panel>
      ) : (
        <Panel id="nostradamus-games" title={tr('Games')}>
          <div className="blitz-table-bar">
            <span>{past ? tr('Every game, newest first.') : tr('The games still running, newest first.')}</span>
            <label className="blitz-toggle">
              <input type="checkbox" checked={past} onChange={(e) => setPast(e.target.checked)} /> {tr('Show past games')}
            </label>
          </div>
          {shownGames(editions.data.editions, past).length === 0 ? (
            <p className="muted">{past ? tr('No game yet.') : tr('No game is running.')}</p>
          ) : (
            <ScrollTable label={tr('Nostradamus games')}>
              <table className="leaderboard-table blitz-table">
                <caption className="visually-hidden">{tr('Nostradamus games, newest first')}</caption>
                <thead>
                  <tr>
                    <th scope="col">{tr('Game')}</th>
                    <th scope="col">{tr('Tournament')}</th>
                    <th scope="col">{tr('Status')}</th>
                  </tr>
                </thead>
                <tbody>
                  {shownGames(editions.data.editions, past).map((g) => (
                    <tr key={g.slug}>
                      <th scope="row">
                        <a href={nostradamusHref(g.slug)}>{g.name}</a>
                      </th>
                      <td>{g.tournament}</td>
                      <td>{gameStatus(g, now)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </ScrollTable>
          )}
        </Panel>
      )}
    </>
  );
}

/** GamePage is one game: its header, the player's place, and tabs for its standings and its rounds (one shown at a time, the open or latest first). */
function GamePage({ apiUrl, edition }: { apiUrl: string; edition: string }) {
  const [asked, setAsked] = useState(0);
  const [hash, setHash] = useHash();
  const [round, setRound] = useState<number | null>(null);
  const game = useKeptLoad(`game-${asked}`, () => nostradamusGame(apiUrl, edition));
  const place = useKeptLoad(`mine-${asked}`, () => myPlace(apiUrl, edition));
  const reload = () => setAsked((n) => n + 1);
  const back = { href: '/nostradamus/', label: tr('Every Nostradamus game') };
  if (game.kind !== 'ready') {
    return (
      <>
        <PageHeader icon="🔮" title={tr('Nostradamus')} back={back} />
        <Waiting load={game} what="the game" />
      </>
    );
  }
  const g = game.data;
  const mine = place.kind === 'ready' ? place.data : null;
  const shown = round ?? startingRound(g.rounds, new Date());
  const openRound = (id: number) => {
    setRound(id);
    setHash('rounds');
  };
  const panels = {
    standings: { label: tr('Standings'), panel: <Standings game={g} /> },
    rounds: { label: tr('Rounds'), panel: <RoundsPanel apiUrl={apiUrl} game={g} place={mine} shown={shown} onPick={setRound} onSaved={reload} /> },
  };
  return (
    <>
      <PageHeader
        icon="🔮"
        title={g.name}
        back={back}
        subtitle={`${g.tournament}. ${gameStatus({ finished: g.finished, open_until: openUntil(g.rounds, new Date()) }, new Date())}.`}
      >
        <div className="page-header-subtitle">{RULES}</div>
      </PageHeader>
      <Panels>
        <JoinBox apiUrl={apiUrl} game={g} place={mine} onChange={reload} onOpen={openRound} />
        <Panel label={tr('Standings and rounds')}>
          <SubTabs label={tr('Show')} tabs={VIEWS.map((v) => ({ value: v, ...panels[v] }))} chosen={hashTab(VIEWS, hash)} onChoose={setHash} />
        </Panel>
      </Panels>
    </>
  );
}

/** myPlace reads the player's place in the game, asking the server only when someone seems signed in. */
function myPlace(apiUrl: string, edition: string): Promise<MyPlace> {
  return seemsSignedIn(browserStorage()) ? fetchMyNostradamus(apiUrl, edition) : Promise.resolve({ kind: 'signed-out' });
}

/** JoinBox tells the player where they stand (sign in, link a TTA username, ask to play, waiting, refused, or in) and, once in, how much of each open round they have answered. */
function JoinBox({ apiUrl, game, place, onChange, onOpen }: { apiUrl: string; game: NostradamusGame; place: MyPlace | null; onChange: () => void; onOpen: (round: number) => void }) {
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const state = place === null ? null : joinState(place.kind !== 'signed-out', place.kind === 'signed-in', place.kind === 'signed-in' ? place.mine.status : 'none');
  const ask = async () => {
    setBusy(true);
    const r = await askToPlay(apiUrl, game.slug);
    setBusy(false);
    if (r.ok) onChange();
    else setMessage(r.message);
  };
  return (
    <Panel id="nostradamus-join" title={tr('Your play')}>
      {state === 'sign-in' && (
        <SignInNote text="<1>Sign in</1> to ask to play." />
      )}
      {state === 'link' && (
        <Note><Tr text="Link your account to your TTA username on <1>your account page</1>, then ask to play here." parts={[(words) => <a href={accountHref(window.location.pathname, window.location.search)}>{words}</a>]} /></Note>
      )}
      {state === 'ask' && (
        <p>
          <button type="button" className="btn-antique" disabled={busy} onClick={() => void ask()}>
            {tr('Ask to play')}
          </button>{' '}
          <span className="muted">{tr('An organiser lets you in.')}</span>
        </p>
      )}
      {state === 'requested' && <p>{tr('You have asked to play: an organiser will let you in.')}</p>}
      {state === 'refused' && <p>{tr('An organiser did not let you into this game. Ask them on Discord if you think that is wrong.')}</p>}
      {state === 'play' && <p>{tr('You are in. Answer each round before its deadline; you can change your answers until then.')}</p>}
      {state === 'play' &&
        place?.kind === 'signed-in' &&
        game.rounds
          .filter((r) => roundStage(r, new Date()) === 'open')
          .map((r) => {
            const done = answeredOf(r.questions, place.mine.answers);
            const line = (
              <p>
                <Tr
                  text="<1>{round}</1> is open, {left}: you have answered {answered} of {questions}."
                  parts={[(words) => <strong>{words}</strong>]}
                  values={{ round: r.name, left: r.closes_at ? timeLeft(r.closes_at, new Date()) : '', answered: done.answered, questions: done.of }}
                />{' '}
                <button type="button" className="btn-text" onClick={() => onOpen(r.id)}>
                  {done.answered < done.of ? tr('Answer now') : tr('Change your answers')}
                </button>
              </p>
            );
            return done.answered < done.of ? <Note key={r.id}>{line}</Note> : <Fragment key={r.id}>{line}</Fragment>;
          })}
      {message !== '' && <p role="alert">{message}</p>}
    </Panel>
  );
}

/** RoundsPanel shows one published round, picked from a list: its answer form for an accepted player while it is open, else its questions and, once closed, its results. */
function RoundsPanel({ apiUrl, game, place, shown, onPick, onSaved }: { apiUrl: string; game: NostradamusGame; place: MyPlace | null; shown: number | null; onPick: (round: number) => void; onSaved: () => void }) {
  const now = new Date();
  const round = game.rounds.find((r) => r.id === shown);
  if (round === undefined) return <p className="muted">{tr('No round is published yet.')}</p>;
  const answering = roundStage(round, now) === 'open' && place?.kind === 'signed-in' && place.mine.status === 'accepted';
  return (
    <>
      <div className="blitz-table-bar">
        <span className="nostradamus-round-pick">
          <label htmlFor="nostradamus-round">{tr('Round')}</label>
          <select id="nostradamus-round" className="input-antique" value={round.id} onChange={(e) => onPick(Number(e.target.value))}>
            {[...game.rounds].reverse().map((r) => (
              <option key={r.id} value={r.id}>
                {roundLabel(r, now)}
              </option>
            ))}
          </select>
        </span>
      </div>
      {answering ? <AnswerForm key={round.id} apiUrl={apiUrl} edition={game.slug} round={round} place={place} onSaved={onSaved} /> : <RoundView round={round} place={place} />}
    </>
  );
}

/** AnswerForm is an open round's questions for an accepted player, filled from their saved answers, with tokens to stake on each within the round's least and most. */
function AnswerForm({ apiUrl, edition, round, place, onSaved }: { apiUrl: string; edition: string; round: NostradamusRound; place: MyPlace; onSaved: () => void }) {
  const saved = place.kind === 'signed-in' ? place.mine.answers : [];
  const [draft, setDraft] = useState<Draft>(() => draftFrom(round.questions, saved));
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const zone = viewerZone();
  const save = async () => {
    setBusy(true);
    const r = await sendAnswers(apiUrl, edition, round.id, givenFrom(round.questions, draft));
    setBusy(false);
    setMessage(r.ok ? tr('Saved. You can change your answers until the deadline.') : r.message);
    if (r.ok) onSaved();
  };
  return (
    <section aria-labelledby={`answer-${round.id}`}>
      <PanelHeader id={`answer-${round.id}`} title={tr('{name}: your answers', { name: round.name })} />
      <p className="muted">
        {tr('Closes {time}. Answered {answered} of {questions}. Tokens staked: {tokens}, ±{points} each.', {
          time: round.closes_at ? `${formatInstant(round.closes_at, zone)} (${timeLeft(round.closes_at, new Date())})` : '',
          answered: givenFrom(round.questions, draft).length,
          questions: round.questions.length,
          tokens: tokensText(staked(draft), round),
          points: round.token_points,
        })}
      </p>
      {round.questions.map((q) => (
        <fieldset key={q.id} className="nostradamus-question">
          <legend>
            {q.prompt || q.label} <span className="muted">({questionWorth(q)})</span>
          </legend>
          {q.kind === 'number' || q.choices.length === 0 ? (
            <input
              className="input-antique"
              inputMode={q.kind === 'number' ? 'numeric' : 'text'}
              aria-label={tr('Your answer: {label}', { label: q.label })}
              value={draft[q.id]?.answer[0] ?? ''}
              onChange={(e) => setDraft(choose(draft, q, e.target.value))}
            />
          ) : (
            <div className="nostradamus-choices">
              {q.choices.map((c) => (
                <button
                  key={c.label}
                  type="button"
                  className="btn-antique"
                  aria-pressed={draft[q.id]?.answer.includes(c.label) ?? false}
                  onClick={() => setDraft(choose(draft, q, c.label))}
                >
                  {c.label}
                </button>
              ))}
            </div>
          )}
          {round.tokens_max !== 0 && <TokenStepper label={q.label} value={draft[q.id]?.tokens ?? 0} range={stakeRange(draft, q.id, round.tokens_max)}
            onChange={(n) => setDraft(withStake(draft, q.id, n, round.tokens_max))} />}
        </fieldset>
      ))}
      {tokensShort(draft, round.tokens_min) > 0 && <p className="nostradamus-nudge">{tr('Stake {tokens} to save: this round asks for at least {minimum}.', { tokens: counted(tokensShort(draft, round.tokens_min), 'more token', 'more tokens'), minimum: round.tokens_min ?? 0 })}</p>}
      <p>
        <button type="button" className="btn-antique" disabled={busy || tokensShort(draft, round.tokens_min) > 0} onClick={() => void save()}>
          {tr('Save answers')}
        </button>
      </p>
      {message !== '' && <p role="status">{message}</p>}
    </section>
  );
}

/** tokensText says how many tokens are staked, of the most and at least the fewest the round allows. */
function tokensText(tokens: number, round: { tokens_min: number | null; tokens_max: number | null }): string {
  const text = round.tokens_max === null ? String(tokens) : tr('{tokens} of {most}', { tokens, most: round.tokens_max });
  return round.tokens_min !== null && round.tokens_min > 0 ? `${text} ${tr('(at least {count})', { count: round.tokens_min })}` : text;
}

/** questionWorth says what a question is worth and how many names it takes. */
function questionWorth(q: NostradamusQuestion): string {
  const picks = q.kind === 'set' ? [tr('pick {count}', { count: q.picks })] : [];
  const near = q.near_points > 0 ? [tr('{points} if one off', { points: q.near_points })] : [];
  return [...picks, tr('{points} points', { points: q.points }), ...near].join(', ');
}

/** Standings lists each participant's points in each closed round, and their total, ties sharing a place. */
function Standings({ game }: { game: NostradamusGame }) {
  const ranks = places(game.standings.map((s) => s.total));
  return (
    <section aria-labelledby="nostradamus-standings">
      <PanelHeader id="nostradamus-standings" title={tr('Standings')} />
      {game.standings.length === 0 ? (
        <p className="muted">{tr('No round has its results yet.')}</p>
      ) : (
        <ScrollTable label={tr('Points by round')}>
          <table className="leaderboard-table">
            <caption className="visually-hidden">{tr("{name}: each participant's points in each round with results, and their total", { name: game.name })}</caption>
            <thead>
              <tr>
                <th scope="col" className="num">
                  #
                </th>
                <th scope="col">{tr('Player')}</th>
                {game.scored.map((r) => (
                  <th key={r} scope="col" className="num">
                    {r}
                  </th>
                ))}
                <th scope="col" className="num">
                  {tr('Total')}
                </th>
              </tr>
            </thead>
            <tbody>
              {game.standings.map((s, i) => (
                <tr key={s.name}>
                  <td className="num">{ranks[i]}</td>
                  <td>
                    {shownName(s)}
                    {s.bot && <span className="muted"> {tr('(bot)')}</span>}
                  </td>
                  {s.rounds.map((r) => (
                    <td key={r.round} className={r.missed ? 'num muted' : 'num'} title={r.missed ? tr("Missed: the lowest bot's score") : undefined}>
                      {r.points}
                      {r.missed && <span className="visually-hidden"> {tr('(missed)')}</span>}
                    </td>
                  ))}
                  <td className="num">
                    <strong>{s.total}</strong>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="muted">{tr('A greyed score is a round missed, scored as the lowest of the bots.')}</p>
        </ScrollTable>
      )}
    </section>
  );
}

/** RoundView shows a published round: its questions and deadline while open; once closed, each outcome, the player's own answer, and how many picked each choice. */
function RoundView({ round, place }: { round: NostradamusRound; place: MyPlace | null }) {
  const stage = roundStage(round, new Date());
  const mine = place?.kind === 'signed-in' ? place.mine.answers : [];
  const zone = viewerZone();
  return (
    <section aria-labelledby={`round-${round.id}`}>
      <PanelHeader id={`round-${round.id}`} title={round.name} />
      <p className="muted">
        {stage === 'open' && tr('Open until {time}.', { time: round.closes_at ? `${formatInstant(round.closes_at, zone)}, ${timeLeft(round.closes_at, new Date())}` : '' })}
        {stage === 'awaiting' && tr('Closed for answers: results once the organisers publish them.')}
        {stage === 'closed' && tr('Results are in.')}
      </p>
      {round.questions.map((q) => {
        const my = mine.find((a) => a.question === q.id);
        return (
          <div key={q.id} className="nostradamus-question">
            <h3>{q.prompt || q.label}</h3>
            {stage === 'closed' && <p>{tr('Outcome: {outcome}', { outcome: valuesText(q.outcome) })}</p>}
            {my && (
              <p>
                {tr('Your answer: {answer}', { answer: valuesText(my.answer) })}
                {my.tokens > 0 && ` (${counted(my.tokens, 'token')})`}
              </p>
            )}
            {stage === 'closed' && q.choices.length > 0 && (
              <ul className="nostradamus-poll">
                {q.choices.map((c) => {
                  const p = pollShare(q, c.label);
                  return (
                    <li key={c.label}>
                      <span>{c.label}</span> <meter min={0} max={100} value={p.share} aria-label={`${c.label}: ${p.share}%`} />{' '}
                      <span className="muted">
                        {p.answers} ({p.share}%)
                      </span>
                    </li>
                  );
                })}
              </ul>
            )}
            {stage === 'closed' && q.choices.length === 0 && q.counts.length > 0 && (
              <ul className="nostradamus-poll">
                {q.counts.map((c) => (
                  <li key={c.value}>
                    {c.value}: <span className="muted">{c.answers}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </section>
  );
}

/** TokenStepper sets the tokens staked on an answer: a number field with − and + beside it, kept within range. The field may be cleared while typing; left empty, it counts as none. */
function TokenStepper({ label, value, range, onChange }: { label: string; value: number; range: { min: number; max: number }; onChange: (n: number) => void }) {
  const [text, setText] = useState<string | null>(null);
  const type = (t: string) => {
    setText(t);
    if (/^\d+$/.test(t.trim())) onChange(Number(t));
  };
  const settle = () => {
    if (text !== null && text.trim() === '') onChange(0);
    setText(null);
  };
  return (
    <div className="nostradamus-stake">
      <span>{tr('Tokens')}</span>
      <button type="button" className="btn-antique" aria-label={tr('One token fewer: {label}', { label })} disabled={value <= range.min} onClick={() => onChange(value - 1)}>
        −
      </button>
      <input
        className="input-antique"
        type="text"
        inputMode="numeric"
        pattern="[0-9]*"
        aria-label={tr('Tokens on {label}', { label })}
        value={text ?? String(value)}
        onFocus={(e) => e.currentTarget.select()}
        onChange={(e) => type(e.target.value)}
        onBlur={settle}
      />
      <button type="button" className="btn-antique" aria-label={tr('One token more: {label}', { label })} disabled={value >= range.max} onClick={() => onChange(value + 1)}>
        +
      </button>
    </div>
  );
}
