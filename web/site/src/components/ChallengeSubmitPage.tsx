/** Submitting dominations: for a signed-in player linked to a TTA username, a row per challenge, a review, then saving. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState } from 'react';
import Segmented from '@ttac/shared/Segmented';
import { challengeEntries, challengeHighscores, type ChallengeEntries, type ChallengeHighscores } from '@ttac/shared/ratings';
import { change, sharedMe, type Me, type SaveOutcome } from '../lib/account';
import type { ChallengeTile } from '../lib/challenge-list';
import { bestsOf, proofOwners, recordsBeaten, reviewNotes, submission, type Row } from '../lib/challenge-submit';
import { challengePicture, challengePlayerHref, challengeSets, setLabel, type SetId } from '../lib/challenges';
import { ProofLink } from './ChallengeParts';
import Note from '@ttac/shared/Note';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import SignInNote from './SignInNote';
import { useLoad } from './useLoad';
import Waiting from './Waiting';
import Message from './Message';
import { counted } from '@ttac/shared/numbers';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import Panels from './Panels';
import ScrollTable from './ScrollTable';

const SETS: SetId[] = ['original', 'expansion', 'mix'];

/** ChallengeSubmitPage asks who is signed in, then shows what they may do: the form for a linked player, else what to do first. */
export default function ChallengeSubmitPage({ apiUrl, list }: { apiUrl: string; list: ChallengeTile[] }) {
  const me = useLoad('me', () => sharedMe(apiUrl));
  return (
    <>
      <Intro me={me.kind === 'ready' ? me.data : undefined} />
      <Panels>
        <Examples />
        {me.kind !== 'ready' ? <Waiting load={me} what="your account" /> : <Gate apiUrl={apiUrl} list={list} me={me.data} />}
      </Panels>
    </>
  );
}

function Gate({ apiUrl, list, me }: { apiUrl: string; list: ChallengeTile[]; me: Me | null }) {
  if (me === null || me.member === null) return null;
  if (me.member.banned) {
    return <Message>{tr('Your account may not submit dominations.')}</Message>;
  }
  return <Form apiUrl={apiUrl} list={list} name={me.member.name} />;
}

/** FirstStep says, in the page's introduction, what a visitor must do before submitting: sign in, or get linked. */
function FirstStep({ me }: { me: Me | null | undefined }) {
  if (me === undefined) return null;
  if (me === null) return <SignInNote text="<1>Sign in</1> to submit: your entries are saved under your TTA username." />;
  if (me.member === null) {
    return (
      <Note><Tr text="Your account is not linked to a TTA username yet: <1>connect your CGE account</1> on your account page, and once it is linked you can submit here." parts={[(words) => <a href="/account/#sign-in">{words}</a>]} /></Note>
    );
  }
  return null;
}

function Form({ apiUrl, list, name }: { apiUrl: string; list: ChallengeTile[]; name: string }) {
  const [round, setRound] = useState(0);
  const entries = useLoad(`entries-${round}`, () => challengeEntries(apiUrl));
  const records = useLoad(`records-${round}`, () => challengeHighscores(apiUrl, true));
  const [set, setSet] = useState<SetId>('mix');
  const [rows, setRows] = useState<Record<string, Row>>({});
  const [shared, setShared] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<SaveOutcome | null>(null);
  useEffect(() => setStatus(null), [rows, shared]);

  if (entries.kind !== 'ready') return <Waiting load={entries} what="the entries" />;
  if (records.kind !== 'ready') return <Waiting load={records} what="the records" />;
  const mine = bestsOf(entries.data.entries, name);
  const { entries: chosen, errors } = submission(list, rows, shared);
  const setRow = (id: string, patch: Partial<Row>) => setRows((r) => ({ ...r, [id]: { ...(r[id] ?? { domination: '', proof: '' }), ...patch } }));
  const filledIn = (s: SetId) => chosen.filter((e) => list.find((c) => c.id === e.challenge)?.set === s).length;

  const save = async () => {
    setBusy(true);
    const done = await change(fetch, apiUrl, 'POST', '/v1/me/challenges/entries', { entries: chosen });
    setBusy(false);
    if (!done.ok) {
      setStatus({ kind: 'refused', text: done.message });
      return;
    }
    setStatus({ kind: 'done', text: tr('Saved {entries}.', { entries: counted(chosen.length, 'entry', 'entries') }) });
    setRows({});
    setShared('');
    setReviewing(false);
    setRound((n) => n + 1);
  };

  return (
    <Panels>
      <Panel label={tr('Your submission')}>
        <p><Tr text="Submitting as <1>{name}</1> · <2>your challenges page</2>" parts={[(words) => <strong>{words}</strong>, (words) => <a href={challengePlayerHref(name)}>{words}</a>]} values={{ name }} /></p>
        <label className="challenges-field">
          {tr('Discord link for every entry below without its own (optional, for verification)')}
          <input className="input-antique" type="url" placeholder="https://discord.com/channels/…" value={shared} onChange={(e) => setShared(e.target.value)} />
        </label>
      </Panel>

      {reviewing ? (
        <Review apiUrl={apiUrl} name={name} list={list} chosen={chosen} mine={mine} entries={entries.data} records={records.data} />
      ) : (
        <>
          <div className="view-bar challenges-bar">
            <Segmented
              label={tr('Set')}
              value={set}
              onChange={setSet}
              options={SETS.map((s) => ({ value: s, label: filledIn(s) > 0 ? `${setLabel(s)} (${filledIn(s)})` : setLabel(s) }))}
            />
          </div>
          {challengeSets(list)
            .find((s) => s.id === set)
            ?.groups.map((g) => (
              <Panel key={g.id} id={`submit-${g.id}`} title={g.label}>
                {g.challenges.map((c) => {
                  const row = rows[c.id] ?? { domination: '', proof: '' };
                  const best = mine.get(c.id);
                  return (
                    <div key={c.id} className="challenges-submit-row">
                      <img src={challengePicture(c.id)} alt="" width={56} height={47} loading="lazy" />
                      <div>
                        <div>{c.name}</div>
                        <div className="muted">
                          {c.players}P{best !== undefined && ` · ${tr('your best {score}', { score: best })}`}
                        </div>
                      </div>
                      <input
                        className="input-antique"
                        type="number"
                        step={1}
                        placeholder={tr('Domination')}
                        aria-label={tr('{name} domination', { name: c.name })}
                        value={row.domination}
                        onChange={(e) => setRow(c.id, { domination: e.target.value })}
                      />
                      <input
                        className="input-antique"
                        type="url"
                        placeholder={shared ? tr('uses the link above') : tr('Discord link (optional)')}
                        aria-label={tr('{name} proof link', { name: c.name })}
                        value={row.proof}
                        onChange={(e) => setRow(c.id, { proof: e.target.value })}
                      />
                    </div>
                  );
                })}
              </Panel>
            ))}
        </>
      )}

      <div className="view-bar challenges-bar challenges-submit-bar">
        <div>
          {chosen.length === 0 && errors.length === 0
            ? tr('Nothing entered yet.')
            : tr('{entries} · {proven} with proof', { entries: counted(chosen.length, 'entry', 'entries'), proven: chosen.filter((e) => e.proof_url !== '').length })}
          {errors.length > 0 && (
            <ul className="challenges-errors" role="alert">
              {errors.slice(0, 5).map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          )}
          {status !== null && <OutcomeNotice kind={status.kind} text={status.text} onClose={() => setStatus(null)} />}
        </div>
        {reviewing ? (
          <div className="challenges-bar-group">
            <button type="button" className="btn-antique" disabled={busy} onClick={() => setReviewing(false)}>
              ← {tr('Back to editing')}
            </button>
            <button type="button" className="btn-antique" disabled={busy || chosen.length === 0 || errors.length > 0} onClick={() => void save()}>
              {busy ? tr('Saving…') : tr('Confirm & submit')}
            </button>
          </div>
        ) : (
          <button
            type="button"
            className="btn-antique"
            disabled={chosen.length === 0 || errors.length > 0}
            onClick={() => {
              setReviewing(true);
              window.scrollTo(0, 0);
            }}
          >
            {tr('Check entries')} →
          </button>
        )}
      </div>
    </Panels>
  );
}

interface ReviewProps {
  apiUrl: string;
  name: string;
  list: ChallengeTile[];
  chosen: { challenge: string; domination: number; proof_url: string }[];
  mine: Map<string, number>;
  entries: ChallengeEntries;
  records: ChallengeHighscores;
}

/** Review shows what each entry changes, and anything that looks like a mistake, before saving. */
function Review({ name, list, chosen, mine, entries, records }: ReviewProps) {
  const others = bestsOf(entries.entries, name, true);
  const usedBy = proofOwners(entries.entries);
  const record = new Map(records.challenges.flatMap((c) => (c.record === null ? [] : [[c.id, c.record] as const])));
  const newRecords = recordsBeaten(chosen, new Map([...record].map(([id, r]) => [id, r.domination])));
  return (
    <Panel id="review" title={tr('Check your entries')}>
      <p>
        <Tr
          text={chosen.length === 1 ? 'Saving <1>{count}</1> entry as <2>{name}</2>.' : 'Saving <1>{count}</1> entries as <2>{name}</2>.'}
          parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]}
          values={{ count: chosen.length, name }}
        />
        {newRecords > 0 && ` ★ ${counted(newRecords, 'beats a record', 'beat records')}.`}
      </p>
      <ScrollTable label={tr('Your entries')}>
        <table className="leaderboard-table">
          <caption className="visually-hidden">{tr('The entries you are about to save')}</caption>
          <thead>
            <tr>
              <th scope="col">{tr('Challenge')}</th>
              <th scope="col" className="num">
                {tr('Domination')}
              </th>
              <th scope="col">{tr('Proof')}</th>
              <th scope="col" className="num">
                {tr('Your best')}
              </th>
              <th scope="col" className="num">
                {tr('Record')}
              </th>
              <th scope="col">{tr('Notes')}</th>
            </tr>
          </thead>
          <tbody>
            {chosen.map((e) => {
              const c = list.find((x) => x.id === e.challenge);
              const r = record.get(e.challenge);
              const notes = reviewNotes({
                domination: e.domination,
                proof: e.proof_url,
                best: mine.get(e.challenge),
                record: r?.domination,
                othersBest: others.get(e.challenge),
                reusedBy: e.proof_url === '' ? [] : usedBy(e.proof_url, name),
              });
              return (
                <tr key={e.challenge}>
                  <td>
                    {c?.name ?? e.challenge} {c && <span className="muted">({setLabel(c.set)})</span>}
                  </td>
                  <td className="num challenges-score">{e.domination}</td>
                  <td>{e.proof_url === '' ? <span className="challenge-unverified">{tr('none')}</span> : <ProofLink url={e.proof_url} />}</td>
                  <td className="num muted">{mine.get(e.challenge) ?? '—'}</td>
                  <td className="num muted" title={r ? r.player : tr('No verified record yet')}>
                    {r?.domination ?? '—'}
                  </td>
                  <td>
                    {notes.map((n) => (
                      <span key={n.text} className={`status status-${n.kind}`}>
                        {n.text}
                      </span>
                    ))}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollTable>
    </Panel>
  );
}

/** Intro introduces the page, with the visitor's first step when they have one. */
function Intro({ me }: { me: Me | null | undefined }) {
  return (
    <PageHeader
      title={tr('Submit domination')}
      subtitle={
        <>
          <Tr
            text="Enter your <1>domination</1> for any challenges you like: your final score minus the score of the second-place player. Fill in only the ones you want to add or improve. <2>To get an entry verified</2>, post the screenshots below in the TtA Discord's challenge channel, then right-click the message → <3>Copy Message Link</3> and paste it here. Entries without a link count under “All entries”, not in the official highscores."
            parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>, (words) => <em>{words}</em>]}
          />
        </>
      }
    >
      <FirstStep me={me} />
    </PageHeader>
  );
}

/** Examples shows what to post in Discord for a verified entry. */
function Examples() {
  return (
    <Panel id="examples" title={tr('What to post in Discord')}>
      <div className="challenges-examples">
        <figure>
          <a href="/img/challenge-examples/result.jpg" target="_blank" rel="noopener">
            <img src="/img/challenge-examples/result.jpg" alt={tr('Example: the challenge results screen')} width={1375} height={822} />
          </a>
          <figcaption><Tr text="<1>1. Challenge results</1>: the final scores, with your civilization behind. Domination here: 374 − 293 = <2>81</2>." parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]} /></figcaption>
        </figure>
        <figure>
          <a href="/img/challenge-examples/stats.jpg" target="_blank" rel="noopener">
            <img src="/img/challenge-examples/stats.jpg" alt={tr("Example: the culture graph with every player's leaders and wonders")} width={1373} height={866} />
          </a>
          <figcaption><Tr text="<1>2. Statistics</1>: the culture graph with every player's leaders and wonders." parts={[(words) => <strong>{words}</strong>]} /></figcaption>
        </figure>
        <figure>
          <div className="challenges-example-more" aria-hidden="true">
            ?
          </div>
          <figcaption><Tr text="<1>3. Anything else</1>: post more if you like. The challenges live from discussion! <2>Setting a record?</2> Then please post many more, so others can marvel, discuss and learn how you did it." parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]} /></figcaption>
        </figure>
      </div>
    </Panel>
  );
}
