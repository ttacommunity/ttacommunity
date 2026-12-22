/** The decisions behind players' accounts on the Members tab: which member each linked one belongs to, which are not linked, and how each is named. */
import { hasOwnName, isOpenID, PROVIDER_NAMES } from '@ttac/shared/providers';
import type { AdminAccount } from './admin-api';

/** who names an account by its ways in: each Discord username with its display name when it differs, the email address, a Microsoft or Google account's name, marked as whose it is (its email has its own column), and a CGE login, marked as one. */
export function who(a: AdminAccount): string {
  return a.logins
    .map((l) => {
      if (l.provider === 'cge') return `${l.username} (${PROVIDER_NAMES.cge})`;
      if (isOpenID(l.provider)) return hasOwnName(l.provider, l.username) ? `${l.username} (${PROVIDER_NAMES[l.provider]})` : l.username;
      return l.display_name === '' || l.display_name === l.username ? l.username : `${l.username} (${l.display_name})`;
    })
    .join(' · ');
}

/** signInGroups splits the accounts two ways: linked (by their member's id) and the rest, in the api's order. */
export function signInGroups(rows: readonly AdminAccount[]): { byMember: Map<number, AdminAccount>; unlinked: AdminAccount[] } {
  const byMember = new Map<number, AdminAccount>();
  for (const l of rows) if (l.member_id !== null) byMember.set(l.member_id, l);
  return { byMember, unlinked: rows.filter((l) => l.member_id === null) };
}

/** standing says where an account not linked stands: unlinked by an admin, or not linked yet. */
export function standing(l: AdminAccount): { text: string; detail: string } {
  if (!l.auto_link) return { text: 'unlinked by an admin', detail: 'not linked by Discord name or email again' };
  return { text: 'has not connected a CGE account', detail: '' };
}

/** howLinked says how an account came to be linked: by a recorded Discord name or email, by its CGE account, or by an admin; empty when it is not. */
export function howLinked(l: AdminAccount): string {
  if (l.linked_how === 'match') return 'linked by Discord name or email';
  if (l.linked_how === 'cge') return 'linked by CGE account';
  return l.linked_how === 'approved' ? 'approved' : '';
}
