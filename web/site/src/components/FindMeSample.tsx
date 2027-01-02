/** The Find me button on /design, as a player who is not in the table sees it once pressed. */
import { useState } from 'react';
import FindMe from './FindMe';

/** FindMeSample shows the note when the button is pressed. */
export default function FindMeSample() {
  const [asked, setAsked] = useState(false);
  return <FindMe player="Sample Player" onFind={() => setAsked(true)} note={asked ? 'You are not in these groups.' : undefined} />;
}
