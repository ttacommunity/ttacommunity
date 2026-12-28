/** A page's contents: a folded list of links to each panel of the page, by group, and the link on a panel that leads back to it. */
import { tr } from '@ttac/shared/i18n';
import './PageContents.css';

/** hallAnchor is the id of a tournament's panel on the Hall of Fame. */
export function hallAnchor(slug: string): string {
  return `hof-${slug}`;
}

/** The pages that have contents, each with its own words and the contents' own id. */
export type ContentsOf = 'hall-of-fame';

const CONTENTS: Record<ContentsOf, { id: string; summary: () => string; label: () => string }> = {
  'hall-of-fame': { id: 'hof-contents', summary: () => tr('Contents: jump to a tournament'), label: () => tr('Hall of Fame contents') },
};

/** A part of the contents: its heading and the panels under it, each by its id and name. */
export interface ContentsGroup {
  title: string;
  links: { id: string; name: string }[];
}

/** PageContents lists the page's panels by group, folded until opened; empty groups are left out. */
export default function PageContents({ of, groups }: { of: ContentsOf; groups: ContentsGroup[] }) {
  const c = CONTENTS[of];
  return (
    <details id={c.id} className="page-contents">
      <summary>{c.summary()}</summary>
      <nav aria-label={c.label()}>
        {groups
          .filter((g) => g.links.length > 0)
          .map((g) => (
            <div key={g.title}>
              <h3 className="page-contents-group">{g.title}</h3>
              <ul className="page-contents-list">
                {g.links.map((l) => (
                  <li key={l.id}>
                    <a href={`#${l.id}`}>{l.name}</a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
      </nav>
    </details>
  );
}

/** ContentsLink leads from a panel back to the page's contents. */
export function ContentsLink({ of }: { of: ContentsOf }) {
  return (
    <a className="btn-quiet btn-compact page-contents-link" href={`#${CONTENTS[of].id}`}>
      ↑ {tr('Contents')}
    </a>
  );
}
