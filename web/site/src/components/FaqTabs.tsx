/** The FAQ's topics as the site's tabs: each topic's text comes from the page as the slot named tab0, tab1, … in order; a hidden feature's topic is left out. */
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import type { ReactNode } from 'react';
import { resolveTab, shownTopics } from '../lib/faq';
import { myFeatures } from '../lib/features';
import { useLoad } from './useLoad';

interface Props {
  apiUrl: string;
  /** The tab bar's name for screen readers. */
  label: string;
  /** Each topic's address name and label, in the order of its slot. */
  topics: { tab: string; label: string; feature?: string }[];
  [slot: `tab${number}`]: ReactNode;
}

/** FaqTabs shows the topic the address names, through upstream's aliases, and the first topic otherwise. */
export default function FaqTabs({ apiUrl, label, topics, ...slots }: Props) {
  const [hash, choose] = useHash();
  const features = useLoad('features', () => myFeatures(apiUrl));
  const shown = shownTopics(topics, new Set(features.kind === 'ready' ? features.data.keys() : []));
  const values = shown.map(({ topic }) => topic.tab);
  return (
    <SubTabs
      name={label}
      label={label}
      tabs={shown.map(({ topic, slot }) => ({ value: topic.tab, label: topic.label, panel: slots[`tab${slot}`] }))}
      chosen={resolveTab(hash.slice(1), values)}
      onChoose={choose}
    />
  );
}
