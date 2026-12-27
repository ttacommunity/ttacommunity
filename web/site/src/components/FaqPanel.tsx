/** The FAQ topics' Panel: rendered by Astro apart from FaqTabs, it is told here that it sits inside the page's tabs. */
import type { ComponentProps } from 'react';
import { InTabs } from '@ttac/shared/in-tabs';
import Panel from './Panel';

export default function FaqPanel(props: ComponentProps<typeof Panel>) {
  return (
    <InTabs value={true}>
      <Panel {...props} />
    </InTabs>
  );
}
