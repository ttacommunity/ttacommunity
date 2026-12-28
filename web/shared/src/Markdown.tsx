/** Markdown that admin writes, drawn as the site's text: headings, paragraphs, lists and links as React elements, in the reading look of the panel holding it. */
import { Fragment, type ReactNode } from 'react';
import { parseMarkdown, type Block, type Inline } from './markdown';

function inline(nodes: readonly Inline[]): ReactNode {
  return nodes.map((n, i) => {
    switch (n.kind) {
      case 'text':
        return <Fragment key={i}>{n.text}</Fragment>;
      case 'strong':
        return <strong key={i}>{inline(n.children)}</strong>;
      case 'em':
        return <em key={i}>{inline(n.children)}</em>;
      case 'code':
        return <code key={i}>{n.text}</code>;
      case 'break':
        return <br key={i} />;
      case 'link':
        return n.href.startsWith('http') ? (
          <a key={i} href={n.href} target="_blank" rel="noopener noreferrer">
            {inline(n.children)}
          </a>
        ) : (
          <a key={i} href={n.href}>
            {inline(n.children)}
          </a>
        );
    }
  });
}

function block(b: Block, key: number): ReactNode {
  switch (b.kind) {
    case 'heading':
      return b.level === 3 ? <h3 key={key}>{inline(b.children)}</h3> : <h4 key={key}>{inline(b.children)}</h4>;
    case 'paragraph':
      return <p key={key}>{inline(b.children)}</p>;
    case 'list': {
      const items = b.items.map((item, i) => <li key={i}>{listItem(item)}</li>);
      return b.ordered ? (
        <ol key={key} start={b.start}>
          {items}
        </ol>
      ) : (
        <ul key={key}>{items}</ul>
      );
    }
    case 'code':
      return (
        <pre key={key}>
          <code>{b.text}</code>
        </pre>
      );
    case 'rule':
      return <hr key={key} />;
  }
}

/** listItem draws an item's blocks, a lone paragraph as its words alone, as a tight list shows it. */
function listItem(item: readonly Block[]): ReactNode {
  const only = item[0];
  if (item.length === 1 && only.kind === 'paragraph') return inline(only.children);
  return item.map(block);
}

/** Markdown draws the text it is given; nothing for an empty one. */
export default function Markdown({ text }: { text: string }) {
  return <>{parseMarkdown(text).map(block)}</>;
}
