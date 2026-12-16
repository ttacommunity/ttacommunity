/** The flagged results card of a blitz edition's page. */
import { Fragment, useState } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { resultSummary, roundTitle, turnOrder } from '@ttac/shared/blitz';
import { viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import { outcomeOf, shownAt, succeeded } from '../lib/outcome';
import { gameName, gameView, pairName, flaggedColumns, resetsOf, flaggedGames, reportNote, type AdminBlitzMatch, type AdminBlitzMatchGame, type AdminBlitzRound } from '../lib/blitz-rounds';
import Notice from './Notice';
import AdminTable from './AdminTable';
import AdminCard from './AdminCard';
import Count from '@ttac/shared/Count';
import { type Props } from './BlitzEditionProps';
import { ResultForm } from './BlitzResultForms';

/** FlaggedResults lists the players' reports flagged for an organiser, with a count, as Members lists the requests waiting: each one kept as reported, corrected in place, or reset for the players to report again; it says when none is flagged. */
export function FlaggedResults({ at, ed, regions, onReload, outcome, say }: Omit<Props, 'countries'>) {
  const dialog = useDialog();
  // correcting is the flagged game whose form is open, as "<match>-<game>".
  const [correcting, setCorrecting] = useState<string | null>(null);
  const [resultZone, setResultZone] = useState(viewerZone);
  const flagged = flaggedGames(ed.rounds);
  const resets = resetsOf(ed.rounds);
  const byId = new Map(ed.entrants.map((e) => [e.id, e]));
  const nameOf = (id: number) => byId.get(id)?.name ?? `entrant ${id}`;
  const [flaggedRows, flaggedSort, sortFlagged] = useSort(flagged, flaggedColumns(nameOf));
  const run = async (r: req.Request, done: string) => {
    say(outcomeOf(await req.send(r), done, 'flagged'));
    await onReload();
  };
  const keep = async (r: AdminBlitzRound, m: AdminBlitzMatch, g: AdminBlitzMatchGame, opener: HTMLElement) => {
    const sure = await dialog.confirm(
      { heading: `Keep the reported result of ${gameName(m, g, nameOf)}?`, text: 'The flag is resolved and the result stays as reported. Players still cannot change it; Reset opens it to them again.', action: 'Keep result' },
      opener,
    );
    if (sure) await run(req.keepBlitzReport(at.slug, at.edition, r.id, m.id, g.number), `${gameName(m, g, nameOf)}: report kept.`);
  };
  const reset = async (r: AdminBlitzRound, m: AdminBlitzMatch, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Reset ${pairName(m, nameOf)}?`, text: 'Its result and game go, as if never played; the players can report it again.', action: 'Reset game', final: true }, opener);
    if (sure) await run(req.resetBlitzResult(at.slug, at.edition, r.id, m.id), `${pairName(m, nameOf)} reset: the players can report it again.`);
  };
  return (
    <AdminCard
      id="flagged-title"
      title={
        <>
          Flagged results <Count n={flagged.length} what="flagged" />
        </>
      }
    >
      {dialog.element}
      <p className="muted">A player says their opponent&apos;s report is wrong. Ask both on Discord, then keep it, correct it or reset it.</p>
      <Notice outcome={shownAt(outcome, 'flagged')} onClose={() => say(null)} />
      {flagged.length === 0 && <p className="muted">No reports flagged.</p>}
      {flagged.length > 0 && (
        <AdminTable caption="Reports flagged by a player, oldest round first">
          <thead>
            <tr>
              <SortHeader col="round" sort={flaggedSort} onSort={sortFlagged}>
                Round
              </SortHeader>
              <SortHeader col="game" sort={flaggedSort} onSort={sortFlagged}>
                Game
              </SortHeader>
              <SortHeader col="result" sort={flaggedSort} onSort={sortFlagged}>
                Reported result
              </SortHeader>
              <th scope="col">
                <span className="visually-hidden">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {flaggedRows.map(({ round: r, match: m, game: g }) => (
              <Fragment key={`${m.id}-${g.number}`}>
                <tr>
                  <td>{roundTitle(r.number, ed.format)}</td>
                  <th scope="row">{gameName(m, g, nameOf)}</th>
                  <td>
                    {resultSummary(gameView(m, g, nameOf))}
                    {turnOrder(gameView(m, g, nameOf)) !== '' && <span className="row-detail muted">{turnOrder(gameView(m, g, nameOf))}</span>}
                    <span className="row-detail row-flagged">{reportNote(m, g, nameOf)}</span>
                  </td>
                  <td className="run-buttons">
                    <button type="button" className="btn-antique" onClick={(e) => void keep(r, m, g, e.currentTarget)}>
                      Keep
                    </button>
                    <button type="button" className="btn-antique" aria-expanded={correcting === `${m.id}-${g.number}`} onClick={() => setCorrecting(correcting === `${m.id}-${g.number}` ? null : `${m.id}-${g.number}`)}>
                      Correct
                    </button>
                    {resets.matches.includes(m.id) && (
                      <button type="button" className="btn-antique" onClick={(e) => void reset(r, m, e.currentTarget)}>
                        Reset
                      </button>
                    )}
                  </td>
                </tr>
                {correcting === `${m.id}-${g.number}` && (
                  <tr className="form-row">
                    <td colSpan={4}>
                      <ResultForm
                        at={at}
                        round={r}
                        match={m}
                        start={g.number}
                        nameOf={nameOf}
                        regions={regions}
                        zone={resultZone}
                        onZone={setResultZone}
                        onDone={async (message) => {
                          setCorrecting(null);
                          say(succeeded(message, 'flagged'));
                          await onReload();
                        }}
                        onCancel={() => setCorrecting(null)}
                      />
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </AdminTable>
      )}
    </AdminCard>
  );
}
