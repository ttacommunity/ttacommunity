/** Words for an address, made from a title or a name. */

/** slugOf makes an address from a title: lower-case letters and digits, accents dropped, in words joined by -, at most 40 characters. */
export function slugOf(title: string): string {
  return title
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .slice(0, 40)
    .replace(/^-+|-+$/g, '');
}
