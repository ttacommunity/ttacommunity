/** The site's features that can be hidden, for admins: a table of each with who it is shown to, changed at once. */
import { useEffect, useState } from 'react';
import type { components } from '@ttac/shared/api';
import type { Load } from '@ttac/shared/load';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { loadOf } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { outcomeOf, type Outcome } from '../lib/outcome';
import AdminCard from './AdminCard';
import AdminTable from './AdminTable';
import Notice, { Loading } from './Notice';
import RowSelect from './RowSelect';

type Feature = components['schemas']['AdminFeature'];
type Setting = components['schemas']['FeatureSetting'];

const SETTINGS: readonly { value: Setting; label: string }[] = [
  { value: 'off', label: 'Off' },
  { value: 'admins', label: 'Admins only' },
  { value: 'on', label: 'On' },
];

export default function FeaturesPanel() {
  const [list, setList] = useState<Load<Feature[]>>({ kind: 'loading' });
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const load = async () => setList(loadOf(await req.send<Feature[]>(req.features)));
  useEffect(() => {
    void load();
  }, []);
  const change = async (f: Feature, setting: Setting) => {
    const label = SETTINGS.find((s) => s.value === setting)?.label ?? setting;
    setOutcome(outcomeOf(await req.send(req.setFeature(f.feature, setting)), `${f.name}: ${label}. The site follows within about a minute.`, 'features'));
    await load();
  };
  return (
    <AdminCard id="features-heading" title="Features">
      <p className="muted">
        Features that can be hidden from the site. Off hides one from everyone, its page and data included. Admins only shows it to signed-in admins and
        organisers, to try it before players see it. Most of the site has no setting here.
      </p>
      <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      <Loading load={list} what="the features" />
      {list.kind === 'ready' && list.data.length === 0 && <p className="muted">No feature can be hidden now.</p>}
      {list.kind === 'ready' && list.data.length > 0 && (
        <AdminTable caption="The features that can be hidden, each with who it is shown to">
          <thead>
            <tr>
              <th>Feature</th>
              <th>What it is</th>
              <th>Shown to</th>
              <th>Last changed</th>
            </tr>
          </thead>
          <tbody>
            {list.data.map((f) => (
              <tr key={f.feature}>
                <td>{f.name}</td>
                <td>{f.about}</td>
                <td>
                  <RowSelect label={`Who sees ${f.name}`} value={f.setting} options={SETTINGS} onChange={(s) => void change(f, s)} />
                </td>
                <td>{f.changed_at === null ? 'Never' : formatInstant(f.changed_at, viewerZone())}</td>
              </tr>
            ))}
          </tbody>
        </AdminTable>
      )}
    </AdminCard>
  );
}
