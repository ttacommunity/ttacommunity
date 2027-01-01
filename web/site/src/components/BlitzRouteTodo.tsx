/** What a player does first before they can hear of their blitz games one way: add an email or Discord under Ways in, join the official Discord, or set up a device, with the link to do it. */
import Tr from '@ttac/shared/Tr';
import { todoLink, type Todo } from '../lib/blitz-alerts';
import { TTA_DISCORD } from '../lib/links';

/** BlitzRouteTodo says what todo asks, linking to where it is done. */
export default function BlitzRouteTodo({ todo }: { todo: Todo }) {
  return (
    <Tr
      text={
        todo === 'add-email'
          ? 'Add your email address under <1>Ways in</1>, then open the link we send to confirm it.'
          : todo === 'add-discord'
            ? 'Add Discord under <1>Ways in</1>, with the Discord account you use.'
            : todo === 'join-discord'
              ? 'Our bot can only message members of the official Through the Ages Discord: <1>join it</1> first, then turn this on.'
              : 'None of your devices gets notifications yet: tick Notifications on this device in your <1>notification settings</1> on each phone or computer you want them on.'
      }
      parts={[(words) => <a href={todoLink(todo, TTA_DISCORD)}>{words}</a>]}
    />
  );
}
