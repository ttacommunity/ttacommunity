/** A blitz edition's page, in three tabs: its format and rounds (paired, changed by hand, published, their results recorded), its entrants (searched for and added, edited, dropped, removed), and the standings. */
import { useEffect, useState } from 'react';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { hashTab } from '@ttac/shared/tabs';
import { editionParams, formatLabel, scoringLine } from '@ttac/shared/blitz';
import type { Load } from '@ttac/shared/load';
import { firstError, type AdminBlitzEdition, type AdminMe, loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { type AdminBlitzEntrant } from '../lib/blitz-page';
import { countryNames, type Country } from '@ttac/shared/countries';
import { type Region } from '../lib/zones';
import { loadFailure, shownAt, type Outcome } from '../lib/outcome';
import AdminPage from './AdminPage';
import Notice from './Notice';
import PageHeader from '@ttac/shared/PageHeader';
import AdminCard from './AdminCard';
import SignUpsPanel from './SignUpsPanel';
import { type Edition, type Props } from './BlitzEditionProps';
import { FlaggedResults } from './BlitzFlaggedResults';
import { RoundsPanel } from './BlitzRoundsPanel';
import { EntrantsPanel, AddEntrantPanel } from './BlitzEntrantsPanel';
import { EditionSettings } from './BlitzEditionSettings';
import { StandingsPanel } from './BlitzStandingsPanel';
import './AdminApp.css';

/** BlitzEditionPage loads who is signed in, the edition the address names (?t=&e=), the regions a zone may be and the countries, then its tabs. */
export default function BlitzEditionPage() {
  const [me, setMe] = useState<Load<AdminMe>>({ kind: 'loading' });
  const [ed, setEd] = useState<Load<AdminBlitzEdition>>({ kind: 'loading' });
  const [regions, setRegions] = useState<Region[]>([]);
  const [countries, setCountries] = useState<Country[]>([]);
  const [at, setAt] = useState<Edition | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  // The address is read once mounted: the page is prerendered, where there is no window.
  const load = async () => {
    const named = editionParams(new URLSearchParams(window.location.search));
    setAt(named);
    if (named === null) {
      setEd({ kind: 'error', message: 'This address names no blitz edition. Go back to the Blitz tab.' });
      return;
    }
    const r = await req.send<AdminBlitzEdition>(req.blitzEdition(named.slug, named.edition));
    setEd(loadOf(r));
  };
  useEffect(() => {
    void req.send<AdminMe>(req.me).then((r) =>
      setMe(loadOf(r)),
    );
    void req.send<Region[]>(req.regions).then((r) => (r.ok ? setRegions(r.data) : setOutcome(loadFailure(r.message, 'page'))));
    void req.send<string[]>(req.countries).then((r) => (r.ok ? setCountries(countryNames(r.data)) : setOutcome(loadFailure(r.message, 'page'))));
    void load();
  }, []);
  const error = firstError(me, ed);
  const count = (status: AdminBlitzEntrant['status']) => (ed.kind === 'ready' ? ed.data.entrants.filter((e) => e.status === status).length : 0);

  return (
    <AdminPage me={me} current="blitz" loading={ed.kind === 'loading'} error={error}>
        {ed.kind === 'ready' && at !== null && (
          <>
            <PageHeader
              id="page-title"
              back={{ href: '/#blitz', label: 'Blitz tournaments' }}
              title={`${ed.data.name} ${ed.data.edition}`}
              subtitle={
                <>
                  {formatLabel(ed.data.format)}. {count('active')} in, {count('dropped')} dropped.
                  {ed.data.champion !== null && (
                    <>
                      {' '}
                      Champion: <strong>{ed.data.champion}</strong>.
                    </>
                  )}
                </>
              }
            />
            <Notice outcome={shownAt(outcome, 'page')} />
            <FlaggedResults at={at} ed={ed.data} regions={regions} onReload={load} outcome={outcome} say={setOutcome} />
            <SignUpsPanel slug={at.slug} season={at.edition} shown={ed.data.shown} rounds={ed.data.rounds.length}
              entrants={ed.data.entrants.filter((e) => e.status === 'active').map((e) => ({ id: e.id, name: e.name }))} regions={regions} onEntered={load} />
            <EditionTabs at={at} ed={ed.data} regions={regions} countries={countries} onReload={load} outcome={outcome} say={setOutcome} />
          </>
        )}
    </AdminPage>
  );
}

type View = 'rounds' | 'entrants' | 'standings';

/** EditionTabs shows one of the format and rounds, the entrants (with the form to add one first) or the standings, chosen by its tabs, the site's sub tabs. */
function EditionTabs(props: Props) {
  const [hash, setHash] = useHash();
  return (
    <AdminCard label="Rounds, entrants and standings">
      <SubTabs<View>
        label="Show"
        tabs={[
          {
            value: 'rounds',
            label: 'Rounds',
            panel: (
              <>
                <EditionSettings {...props} />
                <RoundsPanel {...props} />
              </>
            ),
          },
          {
            value: 'entrants',
            label: 'Entrants',
            panel: (
              <>
                <AddEntrantPanel {...props} />
                <EntrantsPanel {...props} />
              </>
            ),
          },
          { value: 'standings', label: 'Standings', panel: <StandingsPanel standings={props.ed.standings} scoring={scoringLine(props.ed.points, props.ed.fide_points)} fixedBy={props.ed.ranks_fixed_by} /> },
        ]}
        chosen={hashTab<View>(['rounds', 'entrants', 'standings'], hash)}
        onChoose={setHash}
      />
    </AdminCard>
  );
}
