/** Admin's news form: an item as fields to fill (times on the admin's own clocks), what it sends, whether it changed, and each audience's name. */
import type { components } from '@ttac/shared/api';
import { clockOrUtc } from '@ttac/shared/time';

export type AdminNewsItem = components['schemas']['AdminNewsItem'];
export type NewsSetting = components['schemas']['NewsSetting'];
export type NewsAudience = components['schemas']['NewsAudience'];

/** NewsDraft is the form: published and bannerUntil as a datetime-local input holds them (YYYY-MM-DDTHH:MM), bannerUntil '' for none. */
export type NewsDraft = { title: string; body: string; link: string; linkText: string; audience: NewsAudience; published: string; bannerUntil: string };

/** AUDIENCES are the audiences in the form's order, each with its name and what choosing it does. */
export const AUDIENCES: { value: NewsAudience; label: string; detail: string }[] = [
  { value: 'news_page', label: 'News page only', detail: 'Listed on the news page, nowhere else.' },
  { value: 'players', label: 'Signed-in players', detail: "Also on signed-in players' account page; on the news page only for them." },
  { value: 'site', label: 'Whole site', detail: 'Also the banner on every page, for everyone, until a newer one, its end or a reader closes it.' },
];

/** audienceLabel names an audience as the form does. */
export function audienceLabel(a: NewsAudience): string {
  return AUDIENCES.find((x) => x.value === a)?.label ?? a;
}

/** localInput writes an instant on zone's clocks as a datetime-local input holds it. */
export function localInput(instant: string, zone: string): string {
  const { day, clock } = clockOrUtc(zone, instant);
  return `${day}T${clock}`;
}

/** emptyDraft is a new item's form, for the news page only, published at the time given. */
export function emptyDraft(published: string): NewsDraft {
  return { title: '', body: '', link: '', linkText: '', audience: 'news_page', published, bannerUntil: '' };
}

/** draftOf fills the form from an item, its times on zone's clocks. */
export function draftOf(n: AdminNewsItem, zone: string): NewsDraft {
  return {
    title: n.title, body: n.body, link: n.link ?? '', linkText: n.link_text ?? '', audience: n.audience, published: localInput(n.published_at, zone),
    bannerUntil: n.banner_until === null ? '' : localInput(n.banner_until, zone),
  };
}

/** settingOf is what the form sends: trimmed, an empty link or link text none, a banner end only for a whole-site item; toInstant reads a form's time as an instant. */
export function settingOf(d: NewsDraft, toInstant: (local: string) => string): NewsSetting {
  const link = d.link.trim();
  const linkText = d.linkText.trim();
  return {
    title: d.title.trim(), body: d.body.trim(), link: link === '' ? null : link, link_text: linkText === '' ? null : linkText, audience: d.audience, published_at: toInstant(d.published),
    banner_until: d.audience === 'site' && d.bannerUntil !== '' ? toInstant(d.bannerUntil) : null,
  };
}

/** draftChanged says whether the form differs from the item once trimmed, as the API trims it. */
export function draftChanged(d: NewsDraft, n: AdminNewsItem, zone: string): boolean {
  const saved = draftOf(n, zone);
  return (
    d.title.trim() !== saved.title || d.body.trim() !== saved.body || d.link.trim() !== saved.link ||
    d.linkText.trim() !== saved.linkText || d.audience !== saved.audience ||
    d.published !== saved.published || (d.audience === 'site' && d.bannerUntil !== saved.bannerUntil)
  );
}
