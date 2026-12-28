/** A tournament's or group's page: the groups it is in; a group's settings and members (and a circuit's card and stories), or a tournament's settings, format and regulations (and, in a circuit, its format in brief), and seasons; and, for an admin, removing it while empty. */
import { useEffect, useState } from 'react';
import { isCircuit } from '@ttac/shared/circuits';
import type { Load } from '@ttac/shared/load';
import { firstError, type AdminMe, type AdminTournament, type AdminTournamentRow, loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import type { Ruleset } from '../lib/rulesets';
import { tournamentParam } from '@ttac/shared/ratings';
import { renamedFrom, tournamentLoad } from '../lib/tournament-page';
import { removable } from '../lib/tournament-groups';
import AdminPage from './AdminPage';
import GroupPage from './GroupPage';
import RelatedCard from './RelatedCard';
import SettingsCard from './SettingsCard';
import LeagueRulesCard from './LeagueRulesCard';
import CardSettings from './CardSettings';
import RegulationsCard from './RegulationsCard';
import FormatSummaryCard from './FormatSummaryCard';
import StoriesSettings from './StoriesSettings';
import SeasonsCard from './SeasonsCard';
import RemoveTournamentCard from './RemoveTournamentCard';
import './AdminApp.css';
import PageHeader from '@ttac/shared/PageHeader';
import AdminCard from './AdminCard';

/** TournamentSettings loads who is signed in and the tournament the address names, then its cards. */
export default function TournamentSettings() {
  const [me, setMe] = useState<Load<AdminMe>>({ kind: 'loading' });
  const [t, setT] = useState<Load<AdminTournament>>({ kind: 'loading' });
  const [rulesets, setRulesets] = useState<Load<Ruleset[]>>({ kind: 'loading' });
  const [all, setAll] = useState<AdminTournamentRow[]>([]);
  const load = async () => {
    const slug = tournamentParam(new URLSearchParams(window.location.search));
    if (slug === null) {
      setT({ kind: 'error', message: 'This address names no tournament. Go back to the list.' });
      return;
    }
    const [one, rows] = await Promise.all([
      req.send<AdminTournament>(req.adminTournament(slug)),
      req.send<AdminTournamentRow[]>(req.tournaments),
    ]);
    if (rows.ok) setAll(rows.data);
    setT(tournamentLoad(slug, one, rows));
  };
  useEffect(() => {
    void req.send<AdminMe>(req.me).then((r) =>
      setMe(loadOf(r)),
    );
    void req.send<Ruleset[]>(req.rulesets).then((r) => setRulesets(loadOf(r)));
    void load();
  }, []);
  const error = firstError(me, t, rulesets);

  return (
    <AdminPage me={me} current="tournaments" loading={t.kind === 'loading'} error={error}>
      {t.kind === 'ready' && (
        <>
          <PageHeader
            id="page-title"
            above={<RelatedCard t={t.data} all={all} onReload={load} />}
            title={t.data.name}
            subtitle={renamedFrom(t.data.name, t.data.original_name) === null ? undefined : `Imported as ${renamedFrom(t.data.name, t.data.original_name)}`}
          />
          {t.data.is_group ? (
            <>
              <GroupPage g={t.data} all={all} onReload={load} />
              <CardSettings t={t.data} onReload={load} />
              {isCircuit(t.data.slug) && (
                <>
                  <AdminCard label="This group's Hall of Fame page">
                    <p className="muted">
                      This group has a Hall of Fame page: its stories are set here. Its Format &amp; Regulations box
                      lists each tournament&apos;s format in brief, set on the tournament&apos;s own page.
                    </p>
                  </AdminCard>
                  <StoriesSettings t={t.data} onReload={load} />
                </>
              )}
            </>
          ) : (
            <>
              <SettingsCard t={t.data} rulesets={rulesets.kind === 'ready' ? rulesets.data : []} onChange={(next) => setT({ kind: 'ready', data: next })} />
              {me.kind === 'ready' && me.data.role === 'admin' && (
                <LeagueRulesCard t={t.data} onChange={(next) => setT({ kind: 'ready', data: next })} />
              )}
              <CardSettings t={t.data} onReload={load} />
              <RegulationsCard t={t.data} onReload={load} />
              {isCircuit(t.data.parent) && (
                <FormatSummaryCard t={t.data} group={all.find((r) => r.slug === t.data.parent)?.name ?? t.data.parent} onReload={load} />
              )}
              <StoriesSettings t={t.data} onReload={load} />
              <SeasonsCard t={t.data} rulesets={rulesets.kind === 'ready' ? rulesets.data : []} all={all} onReload={load} />
            </>
          )}
          {me.kind === 'ready' && me.data.role === 'admin' && removable(t.data, all) && (
            <RemoveTournamentCard slug={t.data.slug} name={t.data.name} group={t.data.is_group} />
          )}
        </>
      )}
    </AdminPage>
  );
}
