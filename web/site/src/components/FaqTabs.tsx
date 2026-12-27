/** The FAQ's topics as the site's tabs: each topic's text comes from the page as the slot named tab0, tab1, … in order. */
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import type { ReactNode } from 'react';
import { resolveTab } from '../lib/faq';

interface Props {
  /** The tab bar's name for screen readers. */
  label: string;
  /** Each topic's address name and label, in the order of its slot. */
  topics: { tab: string; label: string }[];
  [slot: `tab${number}`]: ReactNode;
}

/** FaqTabs shows the topic the address names, through upstream's aliases, and the first topic otherwise. */
export default function FaqTabs({ label, topics, ...slots }: Props) {
  const [hash, choose] = useHash();
  const values = topics.map((t) => t.tab);
  return (
    <SubTabs
      name={label}
      label={label}
      tabs={topics.map((t, i) => ({ value: t.tab, label: t.label, panel: slots[`tab${i}`] }))}
      chosen={resolveTab(hash.slice(1), values)}
      onChoose={choose}
    />
  );
}
