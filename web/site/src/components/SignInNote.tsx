/** SignInNote asks a visitor to sign in before taking part: an optional lead, then the text, whose <1>…</1> links to the account page, which comes back to this one once signed in. */
import Note from '@ttac/shared/Note';
import Tr from '@ttac/shared/Tr';
import { accountHref } from '../lib/account';

export default function SignInNote({ lead, text }: { lead?: string; text: string }) {
  return (
    <Note>
      {lead && `${lead} `}
      <Tr text={text} parts={[(words) => <a href={accountHref(window.location.pathname, window.location.search, true)}>{words}</a>]} />
    </Note>
  );
}
