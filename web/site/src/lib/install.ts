/** Installing the site as an app: what this device can be offered, and the browser's install prompt, kept from page load. */

/** InstallOffer is what a device is offered: the browser's install prompt, the iPhone and iPad steps, or nothing. */
export type InstallOffer = 'prompt' | 'apple' | 'none';

/** installOffer picks nothing once the site runs installed, else the browser's prompt when it gave one, else Apple's steps on an iPhone or iPad. */
export function installOffer(c: { installed: boolean; canPrompt: boolean; apple: boolean }): InstallOffer {
  if (c.installed) return 'none';
  if (c.canPrompt) return 'prompt';
  return c.apple ? 'apple' : 'none';
}

/** isAppleTouch says whether the browser is on an iPhone, iPod or iPad; an iPad asking for desktop sites calls itself a Mac with touch. */
export function isAppleTouch(userAgent: string, maxTouchPoints: number): boolean {
  return /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && maxTouchPoints > 1);
}

interface InstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

let saved: InstallPromptEvent | null = null;
let installedNow = false;
const listeners = new Set<() => void>();
const changed = () => listeners.forEach((fn) => fn());

/** keepInstallPrompt holds the browser's install prompt for a button to show later, and forgets it once the site is installed; called once a page. */
export function keepInstallPrompt(): void {
  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault();
    saved = e as InstallPromptEvent;
    changed();
  });
  window.addEventListener('appinstalled', () => {
    saved = null;
    installedNow = true;
    changed();
  });
}

/** onInstallChange calls fn when the prompt arrives or the site is installed, returning the unsubscribe. */
export function onInstallChange(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** thisDeviceOffer is what this browser can be offered now. */
export function thisDeviceOffer(): InstallOffer {
  const installed = installedNow || window.matchMedia('(display-mode: standalone)').matches || (navigator as { standalone?: boolean }).standalone === true;
  return installOffer({ installed, canPrompt: saved !== null, apple: isAppleTouch(navigator.userAgent, navigator.maxTouchPoints) });
}

/** promptInstall shows the browser's install prompt, which can be shown once; the browser offers it again on a later visit. */
export async function promptInstall(): Promise<void> {
  const e = saved;
  if (e === null) return;
  saved = null;
  changed();
  await e.prompt();
}
