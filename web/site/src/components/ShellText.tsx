/** The page shell's sentences that hold links or bold text, drawn when the site is built, in the language of tr. */
import type { ReactNode } from 'react';
import type { Translate } from '@ttac/shared/i18n';
import { Rich } from '@ttac/shared/Tr';

/** FooterText is what the footer says: the engine, the data (the layout's script fills in the run's facts) and the site's links. */
export function FooterText({ tr }: { tr: Translate }) {
  const links = ['/privacy/', '/terms/', 'mailto:support@ttacommunity.org', 'https://github.com/ttacommunity/ttacommunity'];
  return (
    <>
      <p>
        <Rich text={tr("<1>Through the Ages Rating Engine</1> -- Powered by GlickoD, DANeo's Glicko-2.")} parts={[(words) => <strong>{words}</strong>]} />
      </p>
      <p className="footer-small">
        <Rich
          text={tr('Data from competitive online TTA tournaments<1></1>. • Designed and built by DANeo and UnstableUnicorn')}
          parts={[() => <span className="run-facts" />]}
        />
      </p>
      <p className="footer-small">
        <Rich text={tr('<1>Privacy</1> · <2>Terms</2> · <3>Contact</3> · <4>Source code</4>')} parts={links.map((href) => (words) => <a href={href}>{words}</a>)} />
      </p>
    </>
  );
}

/** LanguageText is the footer's line about a translated page: a computer translated it, with the link (report) that reports a mistake, or it is only in English. */
export function LanguageText({ tr, translated, report }: { tr: Translate; translated: boolean; report: string }) {
  return (
    <p className="footer-small">
      {translated ? (
        <Rich text={tr('This page was translated by a computer and nobody has checked it yet. <1>Report a mistake</1>')} parts={[(words) => <a href={report}>{words}</a>]} />
      ) : (
        tr('This page is only in English for now.')
      )}
    </p>
  );
}

const strong = (words: ReactNode) => <strong>{words}</strong>;

/** BoldText draws a phrase, given in English, whose marks are words in bold. */
export function BoldText({ tr, text }: { tr: Translate; text: string }) {
  return <Rich text={tr(text)} parts={[strong, strong, strong]} />;
}
