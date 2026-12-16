/** The Pulse admin tab: its seasons, the open pact reports, and the 2v2 teams. */
import PulseReportsCard from './PulseReportsCard';
import PulseSeasonsCard from './PulseSeasonsCard';
import PulseTeamsCard from './PulseTeamsCard';

/** PulsePanel shows the tab's three cards. */
export default function PulsePanel() {
  return (
    <>
      <PulseSeasonsCard />
      <PulseReportsCard />
      <PulseTeamsCard />
    </>
  );
}
