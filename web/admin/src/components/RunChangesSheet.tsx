/** The sheet that shows what publishing a run would change on the site: a summary first, then a tab per section. */
import { useEffect, useRef, useState } from 'react';
import Sheet from '@ttac/shared/Sheet';
import Segmented from '@ttac/shared/Segmented';
import { count, signed } from '@ttac/shared/numbers';
import type { Load } from '@ttac/shared/load';
import * as req from '../lib/admin-requests';
import type { RunChanges } from '../lib/admin-api';
import { changesSummary, changesTabs, sectionView, summaryLines, type ChangesTab } from '../lib/runs-view';
import AdminTable from './AdminTable';
import { Loading } from './Notice';

type Section = RunChanges['sections'][number];

function Value({ value }: { value: string | undefined }) {
  return value === undefined ? <span className="muted">none</span> : <>{value}</>;
}

function Summary({ c, onOpen }: { c: RunChanges; onOpen: (tab: ChangesTab) => void }) {
  return (
    <AdminTable caption={`What run ${c.run} changes against run ${c.against}`} captionShown>
      <thead>
        <tr>
          <th scope="col">Section</th>
          <th scope="col">Changes</th>
        </tr>
      </thead>
      <tbody>
        {summaryLines(c).map((l) => (
          <tr key={l.tab}>
            <th scope="row">
              {l.changed ? (
                <button type="button" className="btn-text" onClick={() => onOpen(l.tab)}>
                  {l.name}
                </button>
              ) : (
                l.name
              )}
            </th>
            <td className={l.changed ? undefined : 'muted'}>{l.line}</td>
          </tr>
        ))}
      </tbody>
    </AdminTable>
  );
}

function Ratings({ c }: { c: RunChanges }) {
  const summary = changesSummary(c);
  if (summary.same) return <p>{summary.line}.</p>;
  return (
    <>
      <p>
        {c.ratings} ratings (was {c.ratings_before}), {c.new} new, {c.gone} gone.
        {summary.thresholds.length > 0 &&
          ` Moved more than ${summary.thresholds.map((t) => `${t.points} point${t.points === 1 ? '' : 's'}: ${t.count}`).join('; ')}.`}
      </p>
      {c.biggest.length > 0 && (
        <AdminTable caption="Biggest moves, overall conservative rating" captionShown>
          <thead>
            <tr>
              <th scope="col">Player</th>
              <th scope="col">Before</th>
              <th scope="col">After</th>
              <th scope="col">Change</th>
            </tr>
          </thead>
          <tbody>
            {c.biggest.map((m) => (
              <tr key={m.name}>
                <th scope="row">{m.name}</th>
                <td>{m.before.toFixed(0)}</td>
                <td>{m.after.toFixed(0)}</td>
                <td>{signed(m.change, 0)}</td>
              </tr>
            ))}
          </tbody>
        </AdminTable>
      )}
    </>
  );
}

function Changed({ section }: { section: Section }) {
  const v = sectionView(section);
  if (v.none) return <p>{v.line}</p>;
  return (
    <>
      <AdminTable caption={v.caption} captionShown>
        <thead>
          <tr>
            {v.players && <th scope="col">Player</th>}
            <th scope="col">Where</th>
            <th scope="col">What</th>
            <th scope="col">Before</th>
            <th scope="col">After</th>
          </tr>
        </thead>
        <tbody>
          {v.rows.map((r, i) => (
            <tr key={i}>
              {v.players && <th scope="row">{r.player ?? ''}</th>}
              <td>{r.where}</td>
              <td>{r.what}</td>
              <td>
                <Value value={r.before} />
              </td>
              <td>
                <Value value={r.after} />
              </td>
            </tr>
          ))}
        </tbody>
      </AdminTable>
      {v.more > 0 && <p className="muted">And {count(v.more)} more.</p>}
    </>
  );
}

/** RunChangesSheet compares run with the run the site showed before it, and opens on the summary. */
export default function RunChangesSheet({ run, opener, onClose }: { run: number; opener: HTMLElement; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [load, setLoad] = useState<Load<RunChanges>>({ kind: 'loading' });
  const [tab, setTab] = useState<ChangesTab>('summary');
  useEffect(() => {
    void req.send<RunChanges>(req.runChanges(run)).then((r) => setLoad(r.ok ? { kind: 'ready', data: r.data } : { kind: 'error', message: r.message }));
  }, [run]);
  const c = load.kind === 'ready' ? load.data : null;
  const section = c?.sections.find((s) => s.section === tab);
  return (
    <Sheet dialog={dialog} id="run-changes" title={c === null ? `Run ${run}'s changes` : `Run ${c.run} against run ${c.against}`} opener={opener} onClose={onClose} holds="table">
      <div className="sheet-body">
        <Loading load={load} what="the changes" />
        {c !== null && (
          <>
            <Segmented label="Changes" look="tabs" options={changesTabs(c)} value={tab} onChange={setTab} />
            {tab === 'summary' && <Summary c={c} onOpen={setTab} />}
            {tab === 'ratings' && <Ratings c={c} />}
            {section !== undefined && <Changed section={section} />}
          </>
        )}
      </div>
    </Sheet>
  );
}
