/** The Hall of Fame's contents: a folded list of links to each panel of the page, and the link on a panel that leads back to it. */
import { tr } from '@ttac/shared/i18n';
import './HallContents.css';

/** hallAnchor is the id of a tournament's panel on the Hall of Fame. */
export function hallAnchor(slug: string): string {
  return `hof-${slug}`;
}

/** A part of the contents: its heading and the panels under it, each by its id and name. */
export interface ContentsGroup {
  title: string;
  links: { id: string; name: string }[];
}

/** HallContents lists the page's panels by group, folded until opened; empty groups are left out. */
export default function HallContents({ groups }: { groups: ContentsGroup[] }) {
  return (
    <details id="hof-contents" className="hof-contents">
      <summary>{tr('Contents: jump to a tournament')}</summary>
      <nav aria-label={tr('Hall of Fame contents')}>
        {groups
          .filter((g) => g.links.length > 0)
          .map((g) => (
            <div key={g.title}>
              <h3 className="hof-sub">{g.title}</h3>
              <ul className="hof-contents-list">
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

/** ContentsLink leads from a panel back to the contents. */
export function ContentsLink() {
  return (
    <a className="btn-quiet btn-compact hof-contents-link" href="#hof-contents">
      ↑ {tr('Contents')}
    </a>
  );
}
