/** The account page: how to sign in, with Discord, an emailed link, Microsoft, Google or a CGE account; once signed in, four tabs: notifications, the news for the player; their own stats; the ways in, connecting a CGE account (which links them to their TTA username), the player's own country and zone and, linked, any ban, and signing out; the data we keep and deleting the account. A first sign-in lands here, with the way back to the page it started from. */
import { useEffect, useState, type SubmitEvent } from 'react';
import SubTabs, { useHash } from '@ttac/shared/SubTabs';
import { hashTab, shownTab } from '@ttac/shared/tabs';
import { useDialog } from '@ttac/shared/Dialog';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import { errorText, type Load } from '@ttac/shared/load';
import { PROVIDER_NAMES } from '@ttac/shared/providers';
import { knownZones, viewerZone } from '@ttac/shared/time';
import { countryNames, type Country } from '@ttac/shared/countries';
import { ACCOUNT_TABS, accountState, accountTab, addWayInHref, addEmail, backLabel, backPath, banNotice, cgeAccount, changeMyDetails, deleteAccount, deleteQuestion, draftChanged, fetchCountries, fetchMe, isFirstSignIn, needsContact, rememberSignedIn, removeQuestion, removeWayIn, saveOutcome, sharedMe, signedInAs, signInHref, signInNotice, signInReturn, SIGNERS, signOut, suggestedCountry, waysIn, withoutSignInParam, zoneOptions, type AccountState, type Done, type Draft, type Me, type AccountTab, type SaveOutcome, type Signer } from '../lib/account';
import { browserStorage } from '@ttac/shared/storage';
import { sendEmailLink } from '../lib/email-sign-in';
import AccountNews from './AccountNews';
import AccountStats from './AccountStats';
import Inset from '@ttac/shared/Inset';
import KeptData from './KeptData';
import Turnstile from './Turnstile';
import Waiting from './Waiting';
import './Account.css';
import Count from '@ttac/shared/Count';
import Note from '@ttac/shared/Note';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import Panels from './Panels';
import AccountPulsePreferences from './AccountPulsePreferences';


type Props = { apiUrl: string; turnstileSitekey: string };

/** SIGNER_LOOKS is how each provider's button looks, and what adding it says (Google's wording follows its branding rules). */
const SIGNER_LOOKS: Record<Signer, { className: string; logo?: { src: string; size: number }; add: string }> = {
  discord: { className: 'btn-antique', add: 'Add Discord' },
  microsoft: { className: 'btn-antique', logo: { src: '/img/microsoft-logo.svg', size: 21 }, add: 'Add Microsoft' },
  google: { className: 'btn-google', logo: { src: '/img/google-logo.svg', size: 20 }, add: 'Add sign-in with Google' },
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
      <PageHeader title="Your account" subtitle="Sign in to take part in what the community runs, as the player you are on CGE." />
      <Panels>
        {notice !== null && (
          <Panel label="Sign-in result" size="reading">
            <OutcomeNotice kind={notice.kind} text={notice.text} onClose={() => setNotice(null)} />
          </Panel>
        )}
        {load.kind !== 'ready' ? (
          <Waiting load={load} what="your account" />
        ) : (
          <Account
            apiUrl={apiUrl}
            turnstileSitekey={turnstileSitekey}
            me={load.data}
            state={accountState(load.data)}
            first={first}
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

type AccountProps = Props & { me: Me | null; state: AccountState; first: boolean; opening: AccountTab; back: string | null; returnTo: string; refresh: () => void };

function Account({ apiUrl, turnstileSitekey, me, state, first, opening, back, returnTo, refresh }: AccountProps) {
  const [hash, setHash] = useHash();
  const shown = shownTab(ACCOUNT_TABS, hashTab(ACCOUNT_TABS, hash) ?? opening);
  const [dataOpened, setDataOpened] = useState(false);
  const [statsOpened, setStatsOpened] = useState(false);
  const [pulseOpened, setPulseOpened] = useState(false);
  const [unread, setUnread] = useState(0);
  useEffect(() => {
    if (shown === 'data') setDataOpened(true);
    if (shown === 'stats') setStatsOpened(true);
    if (shown === 'pulse') setPulseOpened(true);
  }, [shown]);
  if (me === null || state.kind === 'signed-out') return <SignIn apiUrl={apiUrl} turnstileSitekey={turnstileSitekey} returnTo={returnTo} />;
  const who = signedInAs(me);
  const tabs = [
    {
      value: 'stats' as const,
      label: 'Your stats',
      panel: statsOpened && (
        <AccountStats
          apiUrl={apiUrl}
          linked={state.kind === 'linked'}
          playerName={state.kind === 'linked' ? state.member.player : ''}
        />
      ),
    },
    {
      value: 'notifications' as const,
      label: (
        <>
          Notifications
          <Count n={unread} what="unread" />
        </>
      ),
      panel: <AccountNews apiUrl={apiUrl} onUnread={setUnread} />,
    },
    {
      value: 'pulse' as const,
      label: 'TTA Pulse',
      panel:
        state.kind === 'linked' ? (
          pulseOpened && <AccountPulsePreferences apiUrl={apiUrl} back={back} />
        ) : (
          <Inset form="line">
            Your TTA Pulse queue options show once your sign-in is linked to your TTA username: connect your CGE account in <a href="#sign-in">Sign-in &amp; details</a>.
          </Inset>
        ),
    },
    {
      value: 'sign-in' as const,
      label: 'Sign-in & details',
      panel: (
        <Panel label="Sign-in and details" size="reading">
          {state.kind === 'linked' ? <Linked state={state} /> : <p>Connect your CGE account below to link your sign-in to your TTA username, so the site knows which player you are.</p>}
          <CGEConnection apiUrl={apiUrl} me={me} linked={state.kind === 'linked'} />
          <Details apiUrl={apiUrl} me={me} back={back} refresh={refresh} />
          <WaysIn apiUrl={apiUrl} me={me} refresh={refresh} />
          {me.admin_role === 'admin' && <GeminiKeySetting />}
          <SignOut apiUrl={apiUrl} />
        </Panel>
      ),
    },
    {
      value: 'data' as const,
      label: 'Your data',
      panel: dataOpened && (
        <Panel label="Your data" size="reading">
          <KeptData apiUrl={apiUrl} savedZone={me.zone} />
          <DeleteAccount apiUrl={apiUrl} state={state} />
        </Panel>
      ),
    },
  ];
  return (
    <Panel
      id="account-who"
      title={first ? `Welcome, ${me.display_name || me.username}` : who.heading}
      aside={
        state.kind === 'linked' && state.playerHref !== null && (
          <a className="btn-antique" href={state.playerHref}>
            Your player page
          </a>
        )
      }
    >
      {who.detail !== '' && <p className="account-muted">{who.detail}</p>}
      {first && <p>You are signed in. Add your details now, or go back and add them any time from this page.</p>}
      <SubTabs label="Your account" tabs={tabs} chosen={shown} onChoose={setHash} />
    </Panel>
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

function SignIn({ apiUrl, turnstileSitekey, returnTo }: { apiUrl: string; turnstileSitekey: string; returnTo: string }) {
  const [emailOpen, setEmailOpen] = useState(false);
  return (
    <Panel id="account-sign-in" title="Sign in or create an account" size="reading">
      <ul className="account-ways">
        <li>
          <p className="account-muted account-before">
            The account you play Through the Ages with. It proves your TTA username, so you are linked to your player at once, and lets us start games for
            you for <a href="/pulse/">TTA Pulse</a> and tournaments like <a href="/blitz/">US Open</a>.
          </p>
          <a className="btn-antique" href={signInHref(apiUrl, 'cge', returnTo)}>
            Sign in with a CGE account
          </a>
        </li>
        <li>
          <p className="account-muted account-before">
            Where the TTA community, its events and its tournaments are organised. It lets organisers reach you there about the events you enter.
          </p>
          <SignerLink signer="discord" href={signInHref(apiUrl, 'discord', returnTo)}>
            {`Sign in with ${PROVIDER_NAMES.discord}`}
          </SignerLink>
        </li>
        <li>
          <p className="account-muted account-before">
            However you sign in, you can connect your CGE account afterwards on this page. <a href="/pulse/">TTA Pulse</a> needs it.
          </p>
        </li>
        <li>
          <h3 className="account-other-heading">Other sign-in options</h3>
          <div className="account-options">
            <button
              type="button"
              className="btn-antique"
              aria-expanded={emailOpen}
              aria-controls="account-email-panel"
              onClick={() => setEmailOpen((o) => !o)}
            >
              Sign in with email
            </button>
            {(['microsoft', 'google'] as const).map((p) => (
              <SignerLink key={p} signer={p} href={signInHref(apiUrl, p, returnTo)}>
                {`Sign in with ${PROVIDER_NAMES[p]}`}
              </SignerLink>
            ))}
          </div>
          <p className="account-muted">
            Email needs only an inbox: we send a link each time. Microsoft takes any personal, work or school account, and Google any Google account.
          </p>
          {emailOpen && <EmailSignIn apiUrl={apiUrl} turnstileSitekey={turnstileSitekey} back={returnTo} />}
        </li>
      </ul>
      <p className="account-note">
        New here? Your account is created the first time you sign in, however you do it. Signing in means you accept our{' '}
        <a href="/terms/">terms of use</a>.
      </p>
      <p className="account-note account-muted">
        Trouble signing in, or lost access to your sign-in methods? Write to <a href="mailto:support@ttacommunity.org">support@ttacommunity.org</a> and
        we&apos;ll help you back in.
      </p>
      <p className="account-note account-muted">
        We only keep the minimal information needed for signing in and linking your account. For more about what we keep, see our{' '}
        <a href="/privacy/">privacy page</a>.
      </p>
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
    const done = await sendEmailLink(apiUrl, address, token, back);
    setBusy(false);
    setRound((r) => r + 1);
    if (done.ok) setSentTo(address.trim());
    else setProblem(done.message);
  };
  if (sentTo !== '') {
    return (
      <div id="account-email-panel" className="account-email-panel" role="status">
        <p>
          Check your inbox: a sign-in link is on its way to <strong className="account-address">{sentTo}</strong>. It works once, within the hour.
        </p>
        <button type="button" className="btn-antique" onClick={() => setSentTo('')}>
          Send another
        </button>
      </div>
    );
  }
  return (
    <div id="account-email-panel" className="account-email-panel">
      <p className="account-muted">We email you a link that signs you in.</p>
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
      <label htmlFor="account-email">Your email address</label>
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
          {busy ? 'Sending…' : 'Email me a sign-in link'}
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
        Linked to <strong>{state.member.name}</strong>
        {state.playerHref !== null && (
          <>
            {' '}
            · <a href={state.playerHref}>your player page</a>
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
    <Note title="Banned" tone="warning">
      <p>You cannot be entered in the events we host. If you think that is a mistake, message the organisers.</p>
      {ban.reason !== '' && <p>Reason: {ban.reason}</p>}
    </Note>
  );
}

/** CGEConnection offers to connect the player's CGE account, which proves their TTA username and links the account at once. Nothing once one is connected (it is among the ways in), or where CGE is not set up. */
function CGEConnection({ apiUrl, me, linked }: { apiUrl: string; me: Me; linked: boolean }) {
  const cge = cgeAccount(apiUrl, me);
  if (cge.kind !== 'connect') return null;
  return (
    <div className="account-form">
      <h3 className="account-subheading">Your CGE account</h3>
      <p className="account-muted">
        {linked
          ? 'Connect the CGE account you play Through the Ages with, to confirm your TTA username and sign in with it.'
          : 'Connect the CGE account you play Through the Ages with: it proves your TTA username, so you are linked at once.'}{' '}
        You sign in at CGE, which tells us only your username there, and asks whether we may put you into games: <a href="/pulse/">TTA Pulse</a> needs
        that to start your games for you.
      </p>
      <div className="account-row">
        <a className="btn-antique" href={cge.href}>
          Connect CGE account
        </a>
      </div>
    </div>
  );
}

type DetailsProps = { apiUrl: string; me: Me; back: string | null; refresh: () => void };

/** Details is the player's form: their country and zone, saved together. */
function Details({ apiUrl, me, back, refresh }: DetailsProps) {
  const saved: Draft = { country: me.country ?? '', zone: me.zone };
  const [draft, setDraft] = useState<Draft>(saved);
  const [countries, setCountries] = useState<Country[]>([]);
  const [outcome, setOutcome] = useState<SaveOutcome | null>(null);
  const [busy, setBusy] = useState(false);
  const changed = draftChanged(saved, draft);

  useEffect(() => {
    fetchCountries(apiUrl)
      .then((codes) => setCountries(countryNames(codes)))
      .catch(() => setCountries([]));
  }, [apiUrl]);

  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    setBusy(true);
    setOutcome(null);
    const details = changed ? await changeMyDetails(apiUrl, { country: draft.country, zone: draft.zone }) : null;
    setBusy(false);
    setOutcome(saveOutcome(details));
    if (details?.ok === true) refresh();
  };

  const browserZone = viewerZone();
  const suggestion = suggestedCountry(draft.zone, browserZone);
  const suggestionName = countries.find((c) => c.code === suggestion)?.name ?? suggestion;
  return (
    <form className="account-form" onSubmit={(e) => void save(e)}>
      <h3 className="account-subheading">Your details</h3>
      <label htmlFor="account-country">Country, for the flag beside your name</label>
      <div className="account-row">
        <select id="account-country" className="input-antique" value={draft.country} onChange={(e) => setDraft({ ...draft, country: e.target.value })}>
          <option value="">None</option>
          {countries.length === 0 && draft.country !== '' && <option value={draft.country}>{draft.country}</option>}
          {countries.map((c) => (
            <option key={c.code} value={c.code}>
              {c.name}
            </option>
          ))}
        </select>
        {suggestion !== null && suggestion !== draft.country && (
          <button type="button" className="btn-antique" onClick={() => setDraft((d) => ({ ...d, country: suggestion }))}>
            Use {suggestionName}
          </button>
        )}
      </div>
      <label htmlFor="account-zone">Time zone, for pairing and the times shown to you</label>
      <div className="account-row">
        <select id="account-zone" className="input-antique" value={draft.zone} onChange={(e) => setDraft({ ...draft, zone: e.target.value })}>
          {zoneOptions(knownZones(), draft.zone).map((z) => (
            <option key={z} value={z}>
              {z}
            </option>
          ))}
        </select>
        {browserZone !== draft.zone && (
          <button type="button" className="btn-antique" onClick={() => setDraft({ ...draft, zone: browserZone })}>
            Use {browserZone}
          </button>
        )}
      </div>
      <div className="account-row">
        <button type="submit" className="btn-antique" disabled={busy || !changed}>
          {busy ? 'Saving…' : 'Save'}
        </button>
        <BackLink back={back} changed={changed} saved={outcome?.kind === 'done' && !changed} />
      </div>
      <div role="status">
        {outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}
      </div>
    </form>
  );
}

/** WaysIn lists the ways into the account, a connected CGE account among them, each removable while another remains, adds Discord, Microsoft, Google or an email address, changes the email address, and asks for one when nobody could reach the player. */
function WaysIn({ apiUrl, me, refresh }: { apiUrl: string; me: Me; refresh: () => void }) {
  const { ways, canAdd } = waysIn(me);
  const dialog = useDialog();
  const [changing, setChanging] = useState(false);
  const [address, setAddress] = useState('');
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const remove = async (provider: (typeof ways)[number]['provider'], label: string, opener: HTMLElement) => {
    const sure = await dialog.confirm(removeQuestion(provider, label), opener);
    if (!sure) return;
    const done = await removeWayIn(apiUrl, provider);
    setSaid(done.ok ? { ok: true, text: `Removed ${label}.` } : { ok: false, text: done.message });
    if (done.ok) refresh();
  };
  const add = async (e: SubmitEvent) => {
    e.preventDefault();
    setBusy(true);
    const done = await addEmail(apiUrl, address);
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
      <h3 className="account-subheading">Ways you sign in</h3>
      <ul className="account-ways">
        {ways.map((w) => (
          <li key={w.provider} className="account-row">
            <span className="account-way">{w.label}</span>
            {w.changeable && !changing && (
              <button type="button" className="btn-antique" onClick={() => setChanging(true)}>
                Change
              </button>
            )}
            {w.removable && (
              <button type="button" className="btn-antique" onClick={(e) => void remove(w.provider, w.label, e.currentTarget)}>
                Remove
              </button>
            )}
          </li>
        ))}
      </ul>
      {SIGNERS.some((p) => canAdd[p]) && (
        <div className="account-row">
          {SIGNERS.filter((p) => canAdd[p]).map((p) => (
            <SignerLink key={p} signer={p} href={addWayInHref(apiUrl, p)}>
              {SIGNER_LOOKS[p].add}
            </SignerLink>
          ))}
        </div>
      )}
      {needsContact(me) && !changing && (
        <Note>
          We have no way to reach you: you don&apos;t use Discord here, and we have no email address for you. Add one below, so organisers can contact you
          about events you sign up for.
        </Note>
      )}
      {(canAdd.email || changing) && (
        <form className="account-form" onSubmit={(e) => void add(e)}>
          {changing ? (
            <label htmlFor="account-add-email">Your new email address. We email it a link: opening it changes your address, and the old one stops signing you in.</label>
          ) : (
            <>
              <label htmlFor="account-add-email">Add an email address to enable signing in using email.</label>
              {!needsContact(me) && (
                <p className="account-muted">It also enables Admins and Organisers to contact you for events you sign up for if you don't have Discord.</p>
              )}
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
              {busy ? 'Sending…' : changing ? 'Email me a link to change it' : 'Email me a link to add it'}
            </button>
            {changing && (
              <button type="button" className="btn-antique" onClick={() => setChanging(false)}>
                Cancel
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

/** GeminiKeySetting stores an optional browser-local Gemini API key for admin screenshot parsing. */
function GeminiKeySetting() {
  const STORAGE_KEY = 'ttac_gemini_api_key';
  const [key, setKey] = useState(() => {
    try {
      return window.localStorage.getItem(STORAGE_KEY) ?? '';
    } catch {
      return '';
    }
  });
  const [saved, setSaved] = useState(false);

  const save = () => {
    try {
      if (key.trim()) window.localStorage.setItem(STORAGE_KEY, key.trim());
      else window.localStorage.removeItem(STORAGE_KEY);
      setSaved(true);
    } catch {
      // ignore storage errors
    }
  };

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
              setSaved(false);
              try {
                window.localStorage.removeItem(STORAGE_KEY);
              } catch {
                // ignore storage errors
              }
            }}
          >
            Clear
          </button>
        )}
        <a href="/ratings/cards/sprites/" className="btn-antique">
          🖼️ Manage Learned Sprites
        </a>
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
        Sign out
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
        Delete account
      </button>
      {problem !== '' && <OutcomeNotice kind="refused" text={problem} onClose={() => setProblem('')} />}
    </div>
  );
}
