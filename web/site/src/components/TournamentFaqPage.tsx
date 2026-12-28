/** The tournaments FAQ: its home (the rules every tournament shares, then the active and archived tournaments), or one tournament's full rules at ?t=. */
import { useEffect, useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import Markdown from '@ttac/shared/Markdown';
import PageHeader from '@ttac/shared/PageHeader';
import Tr from '@ttac/shared/Tr';
import { faqHome, faqTournament, type FaqHome, type FaqLink, type TournamentFaq } from '../lib/tournament-faq';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import RegulationsPanel from './RegulationsPanel';

type Load = { state: 'loading' } | { state: 'failed' } | { state: 'ready'; faq: TournamentFaq };

const HOME = '/tournaments/faq/';

export default function TournamentFaqPage({ apiUrl }: { apiUrl: string }) {
  const [slug] = useState(() => new URLSearchParams(window.location.search).get('t'));
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  useEffect(() => {
    let live = true;
    fetch(`${apiUrl}/v1/tournament-faq`, { credentials: 'omit' })
      .then(async (r) => {
        if (!r.ok) throw new Error(`tournament faq: ${r.status}`);
        const faq = (await r.json()) as TournamentFaq;
        if (live) setLoad({ state: 'ready', faq });
      })
      .catch(() => live && setLoad({ state: 'failed' }));
    return () => {
      live = false;
    };
  }, [apiUrl]);
  useEffect(() => {
    // The sections arrive after the page loads, so a link to one of them scrolls there once they are drawn.
    if (load.state === 'ready' && window.location.hash.length > 1) {
      document.getElementById(decodeURIComponent(window.location.hash.slice(1)))?.scrollIntoView();
    }
  }, [load.state]);

  if (load.state !== 'ready') {
    return (
      <>
        <PageHeader icon="📜" title={tr('Tournaments FAQ')} subtitle={tr('How our tournaments run, and the rules they share.')} />
        {load.state === 'loading' && <Message role="status">{tr('Loading the FAQ…')}</Message>}
        {load.state === 'failed' && <Message role="alert">{tr('The FAQ could not be loaded. Try again in a moment.')}</Message>}
      </>
    );
  }
  const today = new Date().toISOString().slice(0, 10);
  if (slug === null) return <Home home={faqHome(load.faq, today)} />;
  return <TournamentRules faq={load.faq} slug={slug} today={today} />;
}

function Home({ home }: { home: FaqHome }) {
  return (
    <>
      <PageHeader icon="📜" title={tr('Tournaments FAQ')} subtitle={tr('How our tournaments run, and the rules they share.')} />
      <Panels>
        {home.sections.map((s) => (
          <Panel key={s.id} id={s.id} title={s.title} holds="text">
            <Markdown text={s.markdown} />
          </Panel>
        ))}
        <Panel id="active" icon="🏆" title={tr('Active tournaments')} holds="text">
          <p>{tr('Each one has its own page of rules: its format, its scoring and how ties are broken.')}</p>
          {home.active.map((g) => (
            <div key={g.title}>
              <h3>{g.title}</h3>
              <Links links={g.tournaments} />
            </div>
          ))}
        </Panel>
        {home.archived.length > 0 && (
          <Panel id="archived" icon="🏛️" title={tr('Archived tournaments')} holds="text">
            <p>{tr('No game for over two years. Their rules stay here for their history, and their results stay in the Hall of Fame.')}</p>
            <Links links={home.archived} />
          </Panel>
        )}
      </Panels>
    </>
  );
}

function Links({ links }: { links: FaqLink[] }) {
  return (
    <ul>
      {links.map((t) => (
        <li key={t.href}>
          <a href={t.href}>{t.name}</a>
        </li>
      ))}
    </ul>
  );
}

function TournamentRules({ faq, slug, today }: { faq: TournamentFaq; slug: string; today: string }) {
  const t = faqTournament(faq, slug, today);
  const back = { href: HOME, label: tr('Tournaments FAQ') };
  if (t === null) {
    return (
      <>
        <PageHeader icon="📜" title={tr('Tournaments FAQ')} back={back} />
        <Message><Tr text="The FAQ has no tournament by that name. <1>See every tournament in the FAQ</1>." parts={[(words) => <a href={HOME}>{words}</a>]} /></Message>
      </>
    );
  }
  return (
    <>
      <PageHeader icon="🏆" title={t.name} subtitle={t.group === '' ? undefined : t.group} back={back} tag={t.archived ? <span className="tag">{tr('Archived')}</span> : undefined}>
        <p>
          <a href={t.href}>{tr('Its seasons, games and results')} →</a>
        </p>
      </PageHeader>
      {t.box === null ? <Message>{tr('Its rules have not been written here yet.')}</Message> : <Panels><RegulationsPanel rules={{ box: t.box, faq: null }} rated={false} /></Panels>}
    </>
  );
}
