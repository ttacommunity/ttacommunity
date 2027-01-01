/** The Sign-ups tab: CGE's tournaments shared with us, each with its latest stage's players by where they stand and when a stage of it last finished, and a button that reads them again. */
import { useEffect, useState } from 'react';
import Segmented from '@ttac/shared/Segmented';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import { count } from '@ttac/shared/numbers';
import { formatDate, viewerZone } from '@ttac/shared/time';
import * as req from '../lib/admin-requests';
import { TOURNAMENT_COLUMNS, fetchLine, inOrder, tournamentFilters, tournamentHref, tournamentStateLabel, tournamentsShown, type SignUps, type TournamentFilter } from '../lib/cge-sign-ups';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import { CountCells, CountHeaders } from './CgeSignUpCounts';
import { LoadNotice } from './Notice';
import SaveBar from './SaveBar';
import { useCgeFetch } from './useCgeFetch';

/** CgeSignUpsPanel loads the tournaments read from CGE, again while a read is going, and lists those the filter chooses. */
export default function CgeSignUpsPanel() {
  const [signUps, setSignUps] = useState<SignUps | null>(null);
  const [message, setMessage] = useState('');
  const [filter, setFilter] = useState<TournamentFilter>('current');
  const load = () => req.send<SignUps>(req.cgeSignUps).then((r) => (r.ok ? setSignUps(r.data) : setMessage(r.message)));
  useEffect(() => {
    void load();
  }, []);
  const running = signUps !== null && signUps.running;
  const { saving, fetch } = useCgeFetch(load, running);
  const zone = viewerZone();
  const [shown, sort, sortBy] = useSort(signUps === null ? [] : inOrder(tournamentsShown(signUps.tournaments, filter)), TOURNAMENT_COLUMNS);

  return (
    <AdminCard id="cge-sign-ups-heading" title="Sign-ups">
      <p className="muted">
        The tournaments shared with us on CGE's tournaments website, and who has signed up for the latest stage of each,
        counted by where each player stands. A name opens its stages. Those taking players come first, then those
        running, then the latest to finish a stage. CGE is asked every night; Fetch now asks again, and reads the
        tournaments that are new or changed since.
      </p>
      {message !== '' && <LoadNotice message={message} />}
      {signUps !== null && (
        <>
          <p>
            {fetchLine(
              running,
              signUps.tournaments.map((t) => t.asked_at),
              zone,
            )}
          </p>
          <div className="format-bar">
            <Segmented label="Which tournaments" look="filter" options={tournamentFilters(signUps.tournaments)} value={filter} onChange={setFilter} />
            <div className="format-bar-actions">
              <SaveBar save={saving}>
                <button type="button" className="btn-antique" disabled={running} onClick={() => void fetch()}>
                  Fetch now
                </button>
              </SaveBar>
            </div>
          </div>
          {shown.length === 0 ? (
            <p className="muted">No tournament read from CGE is listed here.</p>
          ) : (
            <AdminTable caption="CGE's tournaments shared with us, each with its latest stage's players">
              <thead>
                <tr>
                  <SortHeader col="name" sort={sort} onSort={sortBy}>
                    Tournament
                  </SortHeader>
                  <th scope="col">State</th>
                  <th scope="col">Stages</th>
                  <th scope="col">Latest</th>
                  <CountHeaders counts="filling" />
                  <SortHeader col="finished" sort={sort} onSort={sortBy}>
                    Last stage finished
                  </SortHeader>
                </tr>
              </thead>
              <tbody>
                {shown.map((t) => (
                  <tr key={t.cge_tournament}>
                    <th scope="row">
                      <a href={tournamentHref(t.cge_tournament)}>{t.name}</a>
                    </th>
                    <td>{tournamentStateLabel(t.state)}</td>
                    <td>{count(t.stages)}</td>
                    <td>{t.latest === undefined ? '' : `Stage ${t.latest.stage}`}</td>
                    <CountCells stage={t.latest} counts="filling" />
                    <td>{t.last_finished_at === undefined ? '' : formatDate(t.last_finished_at, zone)}</td>
                  </tr>
                ))}
              </tbody>
            </AdminTable>
          )}
        </>
      )}
    </AdminCard>
  );
}
