/** Whether a piece sits inside a page's tabs, whose card is already drawn: a card there is a section of it. */
import { createContext, useContext } from 'react';

export const InTabs = createContext(false);

/** useInTabs reports whether the component is inside SubTabs. */
export function useInTabs(): boolean {
  return useContext(InTabs);
}
