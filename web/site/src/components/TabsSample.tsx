/** The /design sample of a page's tabs: one tab with a panel, one with two. */
import SubTabs, { type Tab } from '@ttac/shared/SubTabs';
import { useState } from 'react';
import Panel from './Panel';
import Panels from './Panels';

const TABS: Tab<'champions' | 'records'>[] = [
  {
    value: 'champions',
    label: 'Champions',
    panel: (
      <Panel title="Champions" aside={<span className="tag">12 seasons</span>}>
        <p>A panel in a tab is a section of the tabs' card.</p>
      </Panel>
    ),
  },
  {
    value: 'records',
    label: 'Records',
    panel: (
      <Panels>
        <Panel title="Best seasons">
          <p>Several panels in one tab have a line between them.</p>
        </Panel>
        <Panel title="Highest scores">
          <p>The second panel.</p>
        </Panel>
      </Panels>
    ),
  },
];

export default function TabsSample() {
  const [tab, setTab] = useState<'champions' | 'records'>('records');
  return <SubTabs name="Sample tabs" label="Show" tabs={TABS} chosen={tab} onChoose={setTab} />;
}
