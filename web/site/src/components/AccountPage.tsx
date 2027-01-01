/** The account page: how to sign in, with Discord, an emailed link, Microsoft, Google or a CGE account; once signed in, its tabs: the player's own stats; the news for them; notifications; TTA Pulse; the ways in, connecting a CGE account (which links them to their TTA username), the player's own country and zone and, linked, any ban, and signing out; the data we keep and deleting the account; help and feedback. A first sign-in lands here, with the way back to the page it started from. */
import { saveGeminiKey, savedGeminiKey } from '../lib/gemini-key';
import { useFeature } from './useFeature';
import { pageLanguage, tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState, type ReactNode, type SubmitEvent } from 'react';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { hashTab, shownTab } from '@ttac/shared/tabs';
import { useDialog } from '@ttac/shared/Dialog';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { errorText, type Load } from '@ttac/shared/load';
import { PROVIDER_NAMES } from '@ttac/shared/providers';
import { knownZones, shownZone, viewerZone } from '@ttac/shared/time';
import { countryNames, type Country } from '@ttac/shared/countries';
import { ACCOUNT_TABS, accountState, accountTab, addWayInHref, addEmail, backLabel, backPath, banNotice, cgeAccount, changeMyDetails, deleteAccount, deleteQuestion, draftChanged, fetchCountries, fetchMe, isFirstSignIn, rememberSignedIn, removeQuestion, removeWayIn, saveOutcome, sharedMe, signedInAs, signInHref, signInNotice, signInReturn, SIGNERS, signOut, suggestedCountry, waysIn, withoutSignInParam, zoneOptions, type AccountState, type Done, type Draft, type Me, type AccountTab, type SaveOutcome, type Signer } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import { chooseLanguage, type LanguageCode } from '../lib/account-language';
import { LANGUAGES, languageOf } from '../lib/languages';
import { sendEmailLink } from '../lib/email-sign-in';
import AccountNews from './AccountNews';
import AccountNotifications from './AccountNotifications';
import AccountStats from './AccountStats';
import Inset from '@ttac/shared/Inset';
import AccountFeedback from './AccountFeedback';
import KeptData from './KeptData';
import Turnstile from './Turnstile';
import Waiting from './Waiting';
import './Account.css';
import Count from '@ttac/shared/Count';
import Note from '@ttac/shared/Note';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import PanelHeader from './PanelHeader';
import Panels from './Panels';
import AccountPulsePreferences from './AccountPulsePreferences';


type Props = { apiUrl: string; turnstileSitekey: string };

/** SIGNER_LOOKS is how each provider's button looks, and what adding it says (Google's wording follows its branding rules). */
const SIGNER_LOOKS: Record<Signer, { className: string; logo?: { src: string; size: number }; add: string }> = {
  discord: { className: 'btn-antique', add: tr('Add Discord') },
  microsoft: { className: 'btn-antique', logo: { src: '/img/microsoft-logo.svg', size: 21 }, add: tr('Add Microsoft') },
  google: { className: 'btn-google', logo: { src: '/img/google-logo.svg', size: 20 }, add: tr('Add sign-in with Google') },
};

/** SignerLink is a provider's button: its look and logo, going to href. */
function SignerLink({ signer, href, children }: { signer: Signer; href: string; children: string }) {
  const { className, logo } = SIGNER_LOOKS[signer];
  return (
    <a className={className} href={href}>
      {logo && <img src={logo.src} alt="" width={logo.size} height={logo.size} />}
      {children}
    </a>
  );
}

/** AccountPage asks who is signed in and shows what they can do next. */
export default function AccountPage({ apiUrl, turnstileSitekey }: Props) {
  const [params] = useState(() => new URLSearchParams(window.location.search));
  const [notice, setNotice] = useState(() => signInNotice(params));
  const first = isFirstSignIn(params);
  const [opening] = useState(() => accountTab(window.location.hash, params));
  const back = backPath(params.get('back'));
  const returnTo = signInReturn(params);
  const [load, setLoad] = useState<Load<Me | null>>({ kind: 'loading' });

  useEffect(() => {
    if (params.has('signin')) window.history.replaceState(null, '', withoutSignInParam(window.location.pathname, window.location.search));
    sharedMe(apiUrl)
      .then((me) => {
        rememberSignedIn(browserStorage(), me !== null);
        if (me !== null) window.dispatchEvent(new Event('ttac:signed-in'));
        setLoad({ kind: 'ready', data: me });
      })
      .catch((e: unknown) => setLoad({ kind: 'error', message: errorText(e) }));
  }, [apiUrl, params]);

  // refresh reads the account again after a change.
  const refresh = () =>
    fetchMe(apiUrl)
      .then((me) => setLoad({ kind: 'ready', data: me }))
      .catch((e: unknown) => setLoad({ kind: 'error', message: errorText(e) }));

  return (
    <>
      <PageHeader title={tr('Your account')} subtitle={tr('Sign in to take part in what the community runs, as the player you are on CGE.')} />
      <Panels>
        {load.kind !== 'ready' ? (
          <Waiting load={load} what="your account" />
        ) : (
          <Account
            apiUrl={apiUrl}
            turnstileSitekey={turnstileSitekey}
            me={load.data}
            state={accountState(load.data)}
            first={first}
            notice={notice !== null && <OutcomeNotice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />}
            opening={opening}
            back={back}
            returnTo={returnTo}
            refresh={refresh}
          />
        )}
      </Panels>
    </>
  );
}

type AccountProps = Props & { me: Me | null; state: AccountState; first: boolean; notice: ReactNode; opening: AccountTab; back: string | null; returnTo: string; refresh: () => void };

function Account({ apiUrl, turnstileSitekey, me, state, first, notice, opening, back, returnTo, refresh }: AccountProps) {
  const [hash, setHash] = useHash();
  const shown = shownTab(ACCOUNT_TABS, hashTab(ACCOUNT_TABS, hash) ?? opening);
  const [dataOpened, setDataOpened] = useState(false);
  const [statsOpened, setStatsOpened] = useState(false);
  const [pulseOpened, setPulseOpened] = useState(false);
  const [helpOpened, setHelpOpened] = useState(false);
  const [unread, setUnread] = useState(0);
  useEffect(() => {
    if (shown === 'data') setDataOpened(true);
    if (shown === 'stats') setStatsOpened(true);
    if (shown === 'pulse') setPulseOpened(true);
    if (shown === 'help') setHelpOpened(true);
  }, [shown]);
  if (me === null || state.kind === 'signed-out') return <SignIn apiUrl={apiUrl} turnstileSitekey={turnstileSitekey} notice={notice} returnTo={returnTo} />;
  const who = signedInAs(me);
  const tabs = [
    {
      value: 'stats' as const,
      label: tr('Your stats'),
      panel: statsOpened && (
        <AccountStats
          apiUrl={apiUrl}
          linked={state.kind === 'linked'}
          playerName={state.kind === 'linked' ? state.member.player : ''}
        />
      ),
    },
    {
      value: 'news' as const,
      label: (
        <>
          {tr('News')}
          <Count n={unread} what="unread" />
        </>
      ),
      panel: <AccountNews apiUrl={apiUrl} onUnread={setUnread} />,
    },
    {
      value: 'notifications' as const,
      label: tr('Notifications'),
      panel: <AccountNotifications apiUrl={apiUrl} me={me} linked={state.kind === 'linked'} />,
    },
    {
      value: 'pulse' as const,
      label: 'TTA Pulse',
      panel:
        state.kind === 'linked' ? (
          pulseOpened && <AccountPulsePreferences apiUrl={apiUrl} back={back} />
        ) : (
          <Inset form="line"><Tr text="Your TTA Pulse queue options show once your sign-in is linked to your TTA username: connect your CGE account in <1>Sign-in &amp; details</1>." parts={[(words) => <a href="#sign-in">{words}</a>]} /></Inset>
        ),
    },
    {
      value: 'sign-in' as const,
      label: tr('Sign-in & details'),
      panel: (
        <Panel label={tr('Sign-in and details')} size="reading">
          {state.kind === 'linked' ? <Linked state={state} /> : <p>{tr('Connect your CGE account below to link your sign-in to your TTA username, so the site knows which player you are.')}</p>}
          <CGEConnection apiUrl={apiUrl} me={me} linked={state.kind === 'linked'} />
          <Details apiUrl={apiUrl} me={me} back={back} refresh={refresh} />
          <WaysIn apiUrl={apiUrl} me={me} refresh={refresh} />
          <GeminiKeySetting apiUrl={apiUrl} />
          <SignOut apiUrl={apiUrl} />
        </Panel>
      ),
    },
    {
      value: 'data' as const,
      label: tr('Your data'),
      panel: dataOpened && (
        <Panel label={tr('Your data')} size="reading">
          <KeptData apiUrl={apiUrl} savedZone={me.zone} />
          <DeleteAccount apiUrl={apiUrl} state={state} />
        </Panel>
      ),
    },
    {
      value: 'help' as const,
      label: tr('Help & feedback'),
      panel: helpOpened && <AccountFeedback apiUrl={apiUrl} back={back} zone={shownZone(me.zone, viewerZone())} />,
    },
  ];
  return (
    <SubTabs
      headingId="account-who"
      head={
        <>
          <PanelHeader id="account-who" title={first ? tr('Welcome, {name}', { name: me.display_name || me.username }) : who.heading}>
            {state.kind === 'linked' && state.playerHref !== null && (
              <a className="btn-antique" href={state.playerHref}>
                {tr('Your player page')}
              </a>
            )}
          </PanelHeader>
          {who.detail !== '' && <p className="account-muted">{who.detail}</p>}
          {first && <p>{tr('You are signed in. Add your details now, or go back and add them any time from this page.')}</p>}
          {notice}
        </>
      }
      label={tr('Your account')}
      tabs={tabs}
      chosen={shown}
      onChoose={setHash}
    />
  );
}

/** BackLink goes back to the page the player came from, named for whether leaving now would lose anything. */
function BackLink({ back, changed, saved }: { back: string | null; changed: boolean; saved: boolean }) {
  if (back === null) return null;
  return (
    <a className="btn-antique account-back" href={back}>
      {backLabel(changed, saved)}
    </a>
  );
}

function SignIn({ apiUrl, turnstileSitekey, notice, returnTo }: { apiUrl: string; turnstileSitekey: string; notice: ReactNode; returnTo: string }) {
  const [emailOpen, setEmailOpen] = useState(false);
  return (
    <Panel id="account-sign-in" title={tr('Sign in or create an account')} size="reading">
      {notice}
      <ul className="account-ways">
        <li>
          <p className="account-muted account-before"><Tr text="The account you play Through the Ages with. It proves your TTA username, so you are linked to your player at once, and lets us start games for you for <1>TTA Pulse</1> and tournaments like <2>US Open</2>." parts={[(words) => <a href="/pulse/">{words}</a>, (words) => <a href="/blitz/">{words}</a>]} /></p>
          <a className="btn-antique" href={signInHref(apiUrl, 'cge', returnTo)}>
            {tr('Sign in with a CGE account')}
          </a>
        </li>
        <li>
          <p className="account-muted account-before">
            {tr('Where the TTA community, its events and its tournaments are organised. It lets organisers reach you there about the events you enter.')}
          </p>
          <SignerLink signer="discord" href={signInHref(apiUrl, 'discord', returnTo)}>
            {tr('Sign in with {provider}', { provider: PROVIDER_NAMES.discord })}
          </SignerLink>
        </li>
        <li>
          <p className="account-muted account-before"><Tr text="However you sign in, you can connect your CGE account afterwards on this page. <1>TTA Pulse</1> needs it." parts={[(words) => <a href="/pulse/">{words}</a>]} /></p>
        </li>
        <li>
          <h3 className="account-other-heading">{tr('Other sign-in options')}</h3>
          <div className="account-options">
            <button
              type="button"
              className="btn-antique"
              aria-expanded={emailOpen}
              aria-controls="account-email-panel"
              onClick={() => setEmailOpen((o) => !o)}
            >
              {tr('Sign in with email')}
            </button>
            {(['microsoft', 'google'] as const).map((p) => (
              <SignerLink key={p} signer={p} href={signInHref(apiUrl, p, returnTo)}>
                {tr('Sign in with {provider}', { provider: PROVIDER_NAMES[p] })}
              </SignerLink>
            ))}
          </div>
          <p className="account-muted">
            {tr('Email needs only an inbox: we send a link each time. Microsoft takes any personal, work or school account, and Google any Google account.')}
          </p>
          {emailOpen && <EmailSignIn apiUrl={apiUrl} turnstileSitekey={turnstileSitekey} back={returnTo} />}
        </li>
      </ul>
      <p className="account-note"><Tr text="New here? Your account is created the first time you sign in, however you do it. Signing in means you accept our <1>terms of use</1>." parts={[(words) => <a href="/terms/">{words}</a>]} /></p>
      <p className="account-note account-muted"><Tr text="Trouble signing in, or lost access to your sign-in methods? Write to <1>support@ttacommunity.org</1> and we'll help you back in." parts={[(words) => <a href="mailto:support@ttacommunity.org">{words}</a>]} /></p>
      <p className="account-note account-muted"><Tr text="We only keep the minimal information needed for signing in and linking your account. For more about what we keep, see our <1>privacy page</1>." parts={[(words) => <a href="/privacy/">{words}</a>]} /></p>
    </Panel>
  );
}

/** EmailSignIn is the panel the email option opens: what it does, the form (an address and Turnstile's check, loaded only now), then a link to the inbox. */
function EmailSignIn({ apiUrl, turnstileSitekey, back }: { apiUrl: string; turnstileSitekey: string; back: string }) {
  const [address, setAddress] = useState('');
  const [token, setToken] = useState('');
  const [round, setRound] = useState(0);
  const [sentTo, setSentTo] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const send = async (e: SubmitEvent) => {
    e.preventDefault();
    setBusy(true);
    setProblem('');
    const done = await sendEmailLink(apiUrl, address, token, back, pageLanguage());
    setBusy(false);
    setRound((r) => r + 1);
    if (done.ok) setSentTo(address.trim());
    else setProblem(done.message);
  };
  if (sentTo !== '') {
    return (
      <div id="account-email-panel" className="account-email-panel" role="status">
        <p><Tr text="Check your inbox: a sign-in link is on its way to <1>{email}</1>. It works once, within the hour." parts={[(words) => <strong className="account-address">{words}</strong>]} values={{ email: sentTo }} /></p>
        <button type="button" className="btn-antique" onClick={() => setSentTo('')}>
          {tr('Send another')}
        </button>
      </div>
    );
  }
  return (
    <div id="account-email-panel" className="account-email-panel">
      <p className="account-muted">{tr('We email you a link that signs you in.')}</p>
      <EmailForm
        address={address}
        setAddress={setAddress}
        token={token}
        setToken={setToken}
        round={round}
        busy={busy}
        problem={problem}
        clearProblem={() => setProblem('')}
        turnstileSitekey={turnstileSitekey}
        send={send}
      />
    </div>
  );
}

type EmailFormProps = {
  address: string;
  setAddress: (a: string) => void;
  token: string;
  setToken: (t: string) => void;
  round: number;
  busy: boolean;
  problem: string;
  clearProblem: () => void;
  turnstileSitekey: string;
  send: (e: SubmitEvent) => Promise<void>;
};

/** EmailForm asks for the address, with Turnstile's check, once the player opens it. */
function EmailForm({ address, setAddress, token, setToken, round, busy, problem, clearProblem, turnstileSitekey, send }: EmailFormProps) {
  return (
    <form className="account-form" onSubmit={(e) => void send(e)}>
      <label htmlFor="account-email">{tr('Your email address')}</label>
      <input
        id="account-email"
        className="input-antique"
        type="email"
        autoComplete="email"
        required
        maxLength={254}
        value={address}
        onChange={(e) => setAddress(e.target.value)}
      />
      <Turnstile sitekey={turnstileSitekey} round={round} onToken={setToken} />
      <div className="account-row">
        <button type="submit" className="btn-antique" disabled={busy || token === '' || address.trim() === ''}>
          {busy ? tr('Sending…') : tr('Email me a sign-in link')}
        </button>
      </div>
      {problem !== '' && <OutcomeNotice kind="refused" text={problem} onClose={clearProblem} />}
    </form>
  );
}

/** Linked says which member the player is linked to, with their player page. */
function Linked({ state }: { state: Extract<AccountState, { kind: 'linked' }> }) {
  return (
    <>
      <p>
        <Tr text="Linked to <1>{name}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ name: state.member.name }} />
        {state.playerHref !== null && (
          <>
            {' '}
            · <a href={state.playerHref}>{tr('your player page')}</a>
          </>
        )}
      </p>
      <Banned state={state} />
    </>
  );
}

/** Banned tells a banned member they are kept out of the events we host, and why. */
function Banned({ state }: { state: AccountState }) {
  const ban = banNotice(state);
  if (ban === null) return null;
  return (
    <Note title={tr('Banned')} tone="warning">
      <p>{tr('You cannot be entered in the events we host. If you think that is a mistake, message the organisers.')}</p>
      {ban.reason !== '' && <p>{tr('Reason: {reason}', { reason: ban.reason })}</p>}
    </Note>
  );
}

/** CGEConnection offers to connect the player's CGE account, which proves their TTA username and links the account at once. Nothing once one is connected (it is among the ways in), or where CGE is not set up. */
function CGEConnection({ apiUrl, me, linked }: { apiUrl: string; me: Me; linked: boolean }) {
  const cge = cgeAccount(apiUrl, me);
  if (cge.kind !== 'connect') return null;
  return (
    <div className="account-form">
      <h3 className="account-subheading">{tr('Your CGE account')}</h3>
      <p className="account-muted">
        {linked
          ? tr('Connect the CGE account you play Through the Ages with, to confirm your TTA username and sign in with it.')
          : tr('Connect the CGE account you play Through the Ages with: it proves your TTA username, so you are linked at once.')}{' '}
        <Tr
          text="You sign in at CGE, which tells us only your username there and whether you own the New Leaders & Wonders expansion, and asks whether we may put you into games: <1>TTA Pulse</1> needs that to start your games for you."
          parts={[(words) => <a href="/pulse/">{words}</a>]}
        />
      </p>
      <div className="account-row">
        <a className="btn-antique" href={cge.href}>
          {tr('Connect CGE account')}
        </a>
      </div>
    </div>
  );
}

type DetailsProps = { apiUrl: string; me: Me; back: string | null; refresh: () => void };

/** Details is the player's form: their country, zone and language, saved together; a new language opens the page in it. */
function Details({ apiUrl, me, back, refresh }: DetailsProps) {
  const saved: Draft = { country: me.country ?? '', zone: me.zone };
  const [draft, setDraft] = useState<Draft>(saved);
  const savedLanguage: LanguageCode = me.language ?? languageOf(pageLanguage()).code;
  const [language, setLanguage] = useState<LanguageCode>(savedLanguage);
  const [countries, setCountries] = useState<Country[]>([]);
  const [outcome, setOutcome] = useState<SaveOutcome | null>(null);
  const [busy, setBusy] = useState(false);
  const changed = draftChanged(saved, draft) || language !== savedLanguage;

  useEffect(() => {
    fetchCountries(apiUrl)
      .then((codes) => setCountries(countryNames(codes)))
      .catch(() => setCountries([]));
  }, [apiUrl]);

  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    setBusy(true);
    setOutcome(null);
    const details = draftChanged(saved, draft) ? await changeMyDetails(apiUrl, { country: draft.country, zone: draft.zone }) : null;
    const moved = details?.ok !== false && language !== savedLanguage ? await chooseLanguage(apiUrl, language, browserStorage(), window.location) : null;
    // A language saved opens the page in it, which shows the rest as saved.
    if (moved?.ok === true) return;
    setBusy(false);
    setOutcome(saveOutcome(moved ?? details));
    if (details?.ok === true) refresh();
  };

  const browserZone = viewerZone();
  const suggestion = suggestedCountry(draft.zone, browserZone);
  const suggestionName = countries.find((c) => c.code === suggestion)?.name ?? suggestion;
  return (
    <form className="account-form" onSubmit={(e) => void save(e)}>
      <h3 className="account-subheading">{tr('Your details')}</h3>
      <label htmlFor="account-country">{tr('Country, for the flag beside your name')}</label>
      <div className="account-row">
        <select id="account-country" className="input-antique" value={draft.country} onChange={(e) => setDraft({ ...draft, country: e.target.value })}>
          <option value="">{tr('None')}</option>
          {countries.length === 0 && draft.country !== '' && <option value={draft.country}>{draft.country}</option>}
          {countries.map((c) => (
            <option key={c.code} value={c.code}>
              {c.name}
            </option>
          ))}
        </select>
        {suggestion !== null && suggestion !== draft.country && (
          <button type="button" className="btn-antique" onClick={() => setDraft((d) => ({ ...d, country: suggestion }))}>{tr('Use {country}', { country: suggestionName ?? '' })}</button>
        )}
      </div>
      <label htmlFor="account-zone">{tr('Time zone, for pairing and the times shown to you')}</label>
      <div className="account-row">
        <select id="account-zone" className="input-antique" value={draft.zone} onChange={(e) => setDraft({ ...draft, zone: e.target.value })}>
          {zoneOptions(knownZones(), draft.zone).map((z) => (
            <option key={z} value={z}>
              {z === 'Unknown' ? tr('Unknown') : z}
            </option>
          ))}
        </select>
        {browserZone !== draft.zone && (
          <button type="button" className="btn-antique" onClick={() => setDraft({ ...draft, zone: browserZone })}>{tr('Use {country}', { country: browserZone })}</button>
        )}
      </div>
      <label htmlFor="account-language">{tr('Language, for the site and what we send you')}</label>
      <div className="account-row">
        <select id="account-language" className="input-antique" value={language} onChange={(e) => setLanguage(e.target.value as LanguageCode)}>
          {LANGUAGES.map((l) => (
            <option key={l.code} value={l.code} lang={l.code}>
              {l.name}
            </option>
          ))}
        </select>
      </div>
      <div className="account-row">
        <button type="submit" className="btn-antique" disabled={busy || !changed}>
          {busy ? tr('Saving…') : tr('Save')}
        </button>
        <BackLink back={back} changed={changed} saved={outcome?.kind === 'done' && !changed} />
      </div>
      <div role="status">
        {outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}
      </div>
    </form>
  );
}

/** WaysIn lists the ways into the account, a connected CGE account among them, each removable while another remains, adds Discord, Microsoft, Google or an email address and changes the email address. */
function WaysIn({ apiUrl, me, refresh }: { apiUrl: string; me: Me; refresh: () => void }) {
  const { ways, canAdd } = waysIn(me);
  const expansion = ways.find((w) => w.provider === 'cge')?.expansion;
  const dialog = useDialog();
  const [changing, setChanging] = useState(false);
  const [address, setAddress] = useState('');
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const remove = async (provider: (typeof ways)[number]['provider'], label: string, opener: HTMLElement) => {
    const sure = await dialog.confirm(removeQuestion(provider, label), opener);
    if (!sure) return;
    const done = await removeWayIn(apiUrl, provider);
    setSaid(done.ok ? { ok: true, text: tr('Removed {name}.', { name: label }) } : { ok: false, text: done.message });
    if (done.ok) refresh();
  };
  const add = async (e: SubmitEvent) => {
    e.preventDefault();
    setBusy(true);
    const done = await addEmail(apiUrl, address, pageLanguage());
    setBusy(false);
    const sent = `Check your inbox: open the link sent to ${address.trim()} within the hour to ${changing ? 'change to it' : 'add it'}.`;
    setSaid(done.ok ? { ok: true, text: sent } : { ok: false, text: done.message });
    if (done.ok) {
      setAddress('');
      setChanging(false);
    }
  };
  return (
    <div className="account-form">
      {dialog.element}
      <h3 className="account-subheading">{tr('Ways you sign in')}</h3>
      <ul className="account-ways">
        {ways.map((w) => (
          <li key={w.provider} className="account-row">
            <span className="account-way">
              {w.label} {w.expansion === 'owned' && <span className="tag">{tr('Expansion linked: New Leaders & Wonders')}</span>}
            </span>
            {w.changeable && !changing && (
              <button type="button" className="btn-antique" onClick={() => setChanging(true)}>
                {tr('Change')}
              </button>
            )}
            {w.removable && (
              <button type="button" className="btn-antique" onClick={(e) => void remove(w.provider, w.label, e.currentTarget)}>
                {tr('Remove')}
              </button>
            )}
          </li>
        ))}
      </ul>
      {me.cge_ready && (expansion === 'missing' || expansion === 'unknown') && (
        <Note title={expansion === 'missing' ? tr('No expansion linked') : tr('Do you have the expansion?')}>
          {expansion === 'missing'
            ? tr("CGE says your account doesn't own the New Leaders & Wonders expansion, which TTA Pulse and Blitz matches need. Once you have it, check again: CGE sends you straight back here.")
            : tr("TTA Pulse and Blitz matches need the New Leaders & Wonders expansion, and CGE hasn't told us yet whether you own it. Check now: CGE sends you straight back here.")}{' '}
          <a href={addWayInHref(apiUrl, 'cge')}>{expansion === 'missing' ? tr('Check with CGE again') : tr('Check with CGE')}</a>
        </Note>
      )}
      {SIGNERS.some((p) => canAdd[p]) && (
        <div className="account-row">
          {SIGNERS.filter((p) => canAdd[p]).map((p) => (
            <SignerLink key={p} signer={p} href={addWayInHref(apiUrl, p)}>
              {SIGNER_LOOKS[p].add}
            </SignerLink>
          ))}
        </div>
      )}
      {(canAdd.email || changing) && (
        <form className="account-form" onSubmit={(e) => void add(e)}>
          {changing ? (
            <label htmlFor="account-add-email">{tr('Your new email address. We email it a link: opening it changes your address, and the old one stops signing you in.')}</label>
          ) : (
            <>
              <label htmlFor="account-add-email">{tr('Add an email address to enable signing in using email.')}</label>
              <p className="account-muted">{tr("It also enables Admins and Organisers to contact you for events you sign up for if you don't have Discord.")}</p>
            </>
          )}
          <div className="account-row">
            <input
              id="account-add-email"
              className="input-antique"
              type="email"
              autoComplete="email"
              required
              maxLength={254}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
            />
            <button type="submit" className="btn-antique" disabled={busy || address.trim() === ''}>
              {busy ? tr('Sending…') : changing ? tr('Email me a link to change it') : tr('Email me a link to add it')}
            </button>
            {changing && (
              <button type="button" className="btn-antique" onClick={() => setChanging(false)}>
                {tr('Cancel')}
              </button>
            )}
          </div>
        </form>
      )}
      {said !== null && <OutcomeNotice kind={said.ok ? 'done' : 'refused'} text={said.text} onClose={() => setSaid(null)} />}
    </div>
  );
}

/** leave ends the session with end, then goes to to; refused, it says why through problem. */
async function leave(end: () => Promise<Done>, to: string, problem: (message: string) => void) {
  const done = await end();
  if (!done.ok) {
    problem(done.message);
    return;
  }
  rememberSignedIn(browserStorage(), false);
  window.location.assign(to);
}

/** GeminiKeySetting keeps a player's own Gemini API key in this browser for reading game screenshots, while they see the game cards. */
function GeminiKeySetting({ apiUrl }: { apiUrl: string }) {
  const cards = useFeature(apiUrl, 'game-cards');
  const [key, setKey] = useState(() => savedGeminiKey());
  const [saved, setSaved] = useState(false);

  const save = () => setSaved(saveGeminiKey(key));

  if (cards === null) return null;
  return (
    <section className="account-section">
      <h3>Screenshot parser (Gemini API key)</h3>
      <p className="muted">
        Stored only in this browser for <code>Ctrl+V</code> leader &amp; wonder parsing. Get a key at{' '}
        <a href="https://aistudio.google.com/apikey" target="_blank" rel="noopener noreferrer">
          aistudio.google.com/apikey
        </a>
        .
      </p>
      <div className="account-row">
        <input
          type="password"
          className="input-antique"
          placeholder="Paste Gemini API key"
          value={key}
          onChange={(e) => {
            setKey(e.target.value);
            setSaved(false);
          }}
        />
        <button type="button" className="btn-antique" onClick={save}>
          Save key
        </button>
        {key && (
          <button
            type="button"
            className="btn-antique"
            onClick={() => {
              setKey('');
              saveGeminiKey('');
              setSaved(false);
            }}
          >
            Clear
          </button>
        )}
      </div>
      {saved && <p className="muted">Saved in this browser.</p>}
    </section>
  );
}

/** SignOut signs this browser out. */
function SignOut({ apiUrl }: { apiUrl: string }) {
  const [problem, setProblem] = useState('');
  return (
    <div className="account-sign-out account-row">
      <button type="button" className="btn-antique" onClick={() => void leave(() => signOut(apiUrl), '/account/', setProblem)}>
        {tr('Sign out')}
      </button>
      {problem !== '' && <OutcomeNotice kind="refused" text={problem} onClose={() => setProblem('')} />}
    </div>
  );
}

/** DeleteAccount, once confirmed, deletes the account and signs out everywhere. */
function DeleteAccount({ apiUrl, state }: { apiUrl: string; state: AccountState }) {
  const [problem, setProblem] = useState('');
  const dialog = useDialog();
  const remove = async (opener: HTMLElement) => {
    if (await dialog.confirm(deleteQuestion(state), opener)) await leave(() => deleteAccount(apiUrl), '/account/?signin=deleted', setProblem);
  };
  return (
    <div className="account-sign-out account-row">
      {dialog.element}
      <button type="button" className="btn-antique btn-danger" onClick={(e) => void remove(e.currentTarget)}>
        {tr('Delete account')}
      </button>
      {problem !== '' && <OutcomeNotice kind="refused" text={problem} onClose={() => setProblem('')} />}
    </div>
  );
}
