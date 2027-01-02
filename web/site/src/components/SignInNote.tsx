/** SignInNote asks a visitor to sign in before taking part: an optional lead, then the text, whose <1>…</1> links to the account page, which comes back to this one once signed in. In a page's header (inHeader, in its subtitle) it is a line of the introduction. */
import Note from '@ttac/shared/Note';
import Tr from '@ttac/shared/Tr';
import { accountHref } from '../lib/account';

export default function SignInNote({ lead, text, inHeader = false }: { lead?: string; text: string; inHeader?: boolean }) {
  const words = (
    <>
      {lead && `${lead} `}
      <Tr text={text} parts={[(link) => <a href={accountHref(window.location.pathname, window.location.search, true)}>{link}</a>]} />
    </>
  );
  return inHeader ? <div>{words}</div> : <Note>{words}</Note>;
}
