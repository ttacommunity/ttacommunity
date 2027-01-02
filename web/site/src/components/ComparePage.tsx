/** The compare page: players chosen once, compared on each tab. */
import { tr } from '@ttac/shared/i18n';
import PageHeader from '@ttac/shared/PageHeader';
import { browserStorage } from '@ttac/shared/storage';
import { useEffect, useState, type ComponentType } from 'react';
import { COMPARE_TABS, compareParams, MAX_COMPARED, parseCompareView, type CompareTab, type CompareView } from '../lib/compare';
import { keepSlots } from '../lib/compare-charts';
import { DEFAULT_VIEW } from '../lib/leaderboard-view';
import { recall } from '../lib/remembered';
import { withName } from '../lib/results';
import CompareHeadToHead from './CompareHeadToHead';
import CompareOverTime from './CompareOverTime';
import CompareRatings from './CompareRatings';
import CompareResults, { type CompareTabProps } from './CompareResults';
import { useMyPlayer } from './FindMe';
import PlayerPicker from './PlayerPicker';
import SubpageTabs from './SubpageTabs';
import { useAddressView, type Address } from './useAddressView';
import usePlayerSearch from './usePlayerSearch';
import WinChance from './WinChance';

const ADDRESS: Address<CompareView> = {
  parse: parseCompareView,
  params: compareParams,
  remembers: () => ({ ...DEFAULT_VIEW, ...recall(browserStorage()) }),
};

const TABS: Record<CompareTab, { icon: string; label: string; shows: ComponentType<CompareTabProps> }> = {
  results: { icon: '🏆', label: tr('Tournament Results'), shows: CompareResults },
  'over-time': { icon: '📈', label: tr('Over time'), shows: CompareOverTime },
  'head-to-head': { icon: '⚔️', label: tr('Head to head'), shows: CompareHeadToHead },
  ratings: { icon: '📊', label: tr('Ratings'), shows: CompareRatings },
  'win-chance': { icon: '🎲', label: tr('Win Chance'), shows: WinChance },
};

/** ComparePage compares the players in the address, on the tab it names. */
export default function ComparePage({ apiUrl }: { apiUrl: string }) {
  const { view, go, linkTo } = useAddressView(ADDRESS);
  const [searching, setSearching] = useState(false);
  const everyone = usePlayerSearch(apiUrl, searching || view.players.length === 0).map((p) => p.name);
  const me = useMyPlayer(apiUrl);
  const names = view.players.join(' · ');
  const [slots, setSlots] = useState(() => keepSlots({}, view.players));
  if (view.players.some((p) => !Object.hasOwn(slots, p)) || Object.keys(slots).length !== view.players.length) setSlots(keepSlots(slots, view.players));

  useEffect(() => {
    document.title = names === '' ? tr('Compare Players | Through the Ages') : tr('{names} - Compare Players | Through the Ages', { names });
  }, [names]);

  const picker = view.players.length < MAX_COMPARED && (
    <PlayerPicker inline clearOnSearch players={everyone} value="" me={{ player: me, does: 'add', chosen: view.players }} onFocus={() => setSearching(true)} onPick={(name) => name !== '' && go({ ...view, players: withName(view.players, name) })} />
  );
  const Shown = TABS[view.tab].shows;
  return (
    <>
      <PageHeader centred title={tr('Compare Players')} subtitle={names === '' ? tr('Choose the players once and switch between the tabs.') : names} />
      <SubpageTabs label={tr('What to compare')} tabs={COMPARE_TABS.map((tab) => ({ icon: TABS[tab].icon, label: TABS[tab].label, ...linkTo({ ...view, tab }), current: tab === view.tab }))} />
      <Shown apiUrl={apiUrl} view={view} go={go} picker={picker} slots={slots} />
    </>
  );
}
