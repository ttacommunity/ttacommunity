/** The member's choice of news on their devices, saved as it is changed. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import CheckOption from './CheckOption';
import { fetchNewsPush, saveNewsPush } from '../lib/push';

/** NewsPushOption shows the News switch once the member's choice is known. */
export default function NewsPushOption({ apiUrl }: { apiUrl: string }) {
  const [news, setNews] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: OutcomeKind; text: string } | null>(null);
  useEffect(() => {
    let live = true;
    void fetchNewsPush(apiUrl).then((n) => live && setNews(n));
    return () => {
      live = false;
    };
  }, [apiUrl]);
  if (news === null) return null;
  const change = (on: boolean) => {
    setBusy(true);
    setOutcome(null);
    void saveNewsPush(apiUrl, on)
      .then(() => {
        setNews(on);
        setOutcome({ kind: 'done', text: on ? tr('News will come to your devices.') : tr('News will no longer come to your devices.') });
      })
      .catch((err) => setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : tr('Could not save that.') }))
      .finally(() => setBusy(false));
  };
  return (
    <>
      <CheckOption label={tr('News')} help={tr('Tells your devices when news is posted on the site.')} checked={news} disabled={busy} onChange={change} />
      <span role="status">{outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}</span>
    </>
  );
}
