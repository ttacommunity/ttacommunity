/** The admin page: the site's header with admin's tabs (tournaments, blitz, seeding, members and their sign-ins, data and rating runs, titles and badges, admins, the audit log). */
import { Fragment, useEffect, useState, type ReactNode } from 'react';
import Segmented from '@ttac/shared/Segmented';
import type { Load } from '@ttac/shared/load';
import { type AdminAccount, type AdminBlitzEditionRow, type AdminMe, type AdminTournamentRow, loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { panelsFor, tabFrom, type Panel, type TabKey } from '../lib/admin-tabs';
import { listed } from '../lib/tournament-groups';
import { settingsHref } from '../lib/tournament-page';
import AdminPage from './AdminPage';
import { LoadNotice } from './Notice';
import NewGroupForm from './NewGroupForm';
import TournamentTable from './TournamentTable';
import AdminList from './AdminList';
import RunsPanel from './RunsPanel';
import SyncCard from './SyncCard';
import DataCard from './DataCard';
import StandingsCheckPanel from './StandingsCheckPanel';
import GameChangesPanel from './GameChangesPanel';
import DataTabs from './DataTabs';
import TitlesPanel from './TitlesPanel';
import CardOrderPanel from './CardOrderPanel';
import FaqPanel from './FaqPanel';
import BadgesPanel from './BadgesPanel';
import RulesetsPanel from './RulesetsPanel';
import NotificationsPanel from './NotificationsPanel';
import NewsPanel from './NewsPanel';
import DiscordBotPanel from './DiscordBotPanel';
import CommunityPanel from './CommunityPanel';
import BlitzPanel from './BlitzPanel';
import SeedingPanel from './SeedingPanel';
import CgeSignUpsPanel from './CgeSignUpsPanel';
import PulsePanel from './PulsePanel';
import ChallengesPanel from './ChallengesPanel';
import NostradamusPanel from './NostradamusPanel';
import MembersPanel from './MembersPanel';
import FeaturesPanel from './FeaturesPanel';
import FeedbackPanel from './FeedbackPanel';
import AuditPanel from './AuditPanel';
import MoviesPanel from './MoviesPanel';
import ImagesPanel from './ImagesPanel';
import CardImportPanel from './CardImportPanel';
import CardSpritesPanel from './CardSpritesPanel';
import ReplayCodesPanel from './ReplayCodesPanel';
import './AdminApp.css';
import AdminCard from './AdminCard';

/** Tournaments lists the top-level tournaments and groups, rated or unrated, with New group. */
function Tournaments() {
  const [tournaments, setTournaments] = useState<Load<AdminTournamentRow[]>>({ kind: 'loading' });
  const [making, setMaking] = useState<'group' | 'tournament' | null>(null);
  const [rated, setRated] = useState(true);
  useEffect(() => {
    void req.send<AdminTournamentRow[]>(req.tournaments).then((r) =>
      setTournaments(loadOf(r)),
    );
  }, []);
  return (
    <AdminCard id="tournaments-heading" title="Tournaments">
      <p className="muted">
        Each group of related tournaments once, and each tournament related to nothing. A name opens what is in it;
        Settings opens its settings.
      </p>
      <div className="format-bar">
        <Segmented
          label="Which tournaments"
          options={[
            { value: 'rated', label: 'Rated' },
            { value: 'unrated', label: 'Unrated' },
          ]}
          value={rated ? 'rated' : 'unrated'}
          onChange={(v) => setRated(v === 'rated')}
        />
        <div className="format-bar-actions">
          <button type="button" className="btn-antique" onClick={() => setMaking(making === 'tournament' ? null : 'tournament')} aria-expanded={making === 'tournament'}>
            New tournament
          </button>
          <button type="button" className="btn-antique" onClick={() => setMaking(making === 'group' ? null : 'group')} aria-expanded={making === 'group'}>
            New group
          </button>
        </div>
      </div>
      {making !== null && <NewGroupForm key={making} tournament={making === 'tournament'} />}
      {tournaments.kind === 'loading' && <p className="muted">Loading tournaments…</p>}
      {tournaments.kind === 'error' && <LoadNotice message={tournaments.message} />}
      {tournaments.kind === 'ready' && (
        <TournamentTable
          rows={listed(tournaments.data, rated)}
          all={tournaments.data}
          caption={`Each top-level ${rated ? 'rated' : 'unrated'} tournament or group and its settings`}
          action={(t) => (
            <a className="btn-antique btn-compact" href={settingsHref(t.slug, t.is_group)} aria-label={`Settings for ${t.name}`}>
              Settings
            </a>
          )}
        />
      )}
    </AdminCard>
  );
}

/** SignIns are players' sign-ins, loaded once for the Members tab and the count beside it. */
type SignIns = { accounts: Load<AdminAccount[]>; reload: () => Promise<void> };

/** panel draws one of admin's panels; me is who is signed in, for the admin and members lists; blitz is the editions, loaded once for the Blitz tab and its count. */
function panel(p: Panel, me: AdminMe, signIns: SignIns, blitz: Load<AdminBlitzEditionRow[]>): ReactNode {
  const { name: myName, role } = me;
  switch (p) {
    case 'tournaments':
      return <Tournaments />;
    case 'cards':
      return <CardOrderPanel />;
    case 'rulesets':
      return <RulesetsPanel />;
    case 'faq':
      return <FaqPanel />;
    case 'community':
      return <CommunityPanel />;
    case 'blitz':
      return <BlitzPanel editions={blitz} />;
    case 'seeding':
      return <SeedingPanel />;
    case 'signups':
      return <CgeSignUpsPanel />;
    case 'pulse':
      return <PulsePanel />;
    case 'nostradamus':
      return <NostradamusPanel />;
    case 'challenges':
      return <ChallengesPanel />;
    case 'feedback':
      return <FeedbackPanel role={role} />;
    case 'members':
      return <MembersPanel role={role} accounts={signIns.accounts} reloadAccounts={signIns.reload} />;
    case 'data':
      return <DataCard />;
    case 'games':
      return <GameChangesPanel />;
    case 'runs':
      return (
        <>
          <SyncCard />
          <RunsPanel />
        </>
      );
    case 'standings':
      return <StandingsCheckPanel />;
    case 'card-import':
      return <CardImportPanel />;
    case 'card-sprites':
      return <CardSpritesPanel />;
    case 'replay-codes':
      return <ReplayCodesPanel />;
    case 'titles':
      return <TitlesPanel />;
    case 'badges':
      return <BadgesPanel />;
    case 'admins':
      return <AdminList myName={myName} byDiscordRole={me.roles_from_discord} />;
    case 'notifications':
      return <NotificationsPanel />;
    case 'bot':
      return <DiscordBotPanel />;
    case 'features':
      return <FeaturesPanel />;
    case 'audit':
      return <AuditPanel />;

    case 'movies':
      return <MoviesPanel />;
    case 'images':
      return <ImagesPanel />;
    case 'news':
      return <NewsPanel />;

  }
}

/** AdminApp loads who is signed in, then shows the tab the address names, following it as it changes. */
export default function AdminApp() {
  const [me, setMe] = useState<Load<AdminMe>>({ kind: 'loading' });
  const [tab, setTab] = useState<TabKey>('tournaments');
  const [accounts, setAccounts] = useState<Load<AdminAccount[]>>({ kind: 'loading' });
  const reloadAccounts = async () => {
    const r = await req.send<AdminAccount[]>(req.accounts);
    setAccounts(loadOf(r));
  };
  const [blitz, setBlitz] = useState<Load<AdminBlitzEditionRow[]>>({ kind: 'loading' });
  useEffect(() => {
    void req.send<AdminMe>(req.me).then((r) => {
      setMe(loadOf(r));
      if (!r.ok) return;
      void reloadAccounts();
      void req.send<AdminBlitzEditionRow[]>(req.blitzEditions).then((b) => setBlitz(loadOf(b)));
      const follow = () => setTab(tabFrom(window.location.hash, r.data.role));
      follow();
      window.addEventListener('hashchange', follow);
    });
  }, []);

  return (
    <AdminPage me={me} current={me.kind === 'ready' ? tab : null} loading={me.kind === 'loading'} error={me.kind === 'error' ? me.message : null}>
      {me.kind === 'ready' && tab === 'data' && (
        <DataTabs role={me.data.role} render={(p) => panel(p, me.data, { accounts, reload: reloadAccounts }, blitz)} />
      )}
      {me.kind === 'ready' &&
        tab !== 'data' &&
        panelsFor(tab, me.data.role).map((p) => <Fragment key={p}>{panel(p, me.data, { accounts, reload: reloadAccounts }, blitz)}</Fragment>)}
    </AdminPage>
  );
}
