/** Markdown that admin writes, read into a few kinds of block and inline the site draws as React elements: never HTML, never a link off the web. */
import { fromMarkdown } from 'mdast-util-from-markdown';
import type { Nodes, PhrasingContent, RootContent } from 'mdast';

export type Inline =
  | { kind: 'text'; text: string }
  | { kind: 'strong' | 'em'; children: Inline[] }
  | { kind: 'code'; text: string }
  | { kind: 'link'; href: string; children: Inline[] }
  | { kind: 'break' };

export type Block =
  | { kind: 'heading'; level: 3 | 4; children: Inline[] }
  | { kind: 'paragraph'; children: Inline[] }
  | { kind: 'list'; ordered: boolean; start: number; items: Block[][] }
  | { kind: 'code'; text: string }
  | { kind: 'rule' };

/** safeHref is href when it is an https or http address, a path on the site or a place on the page; else null. */
function safeHref(href: string): string | null {
  return /^(https?:\/\/[^\s/]|\/(?!\/)|#)/i.test(href) ? href : null;
}

function inlines(nodes: readonly PhrasingContent[]): Inline[] {
  return nodes.flatMap((n): Inline[] => {
    switch (n.type) {
      case 'text':
        return [{ kind: 'text', text: n.value }];
      case 'strong':
        return [{ kind: 'strong', children: inlines(n.children) }];
      case 'emphasis':
        return [{ kind: 'em', children: inlines(n.children) }];
      case 'inlineCode':
        return [{ kind: 'code', text: n.value }];
      case 'break':
        return [{ kind: 'break' }];
      case 'link': {
        const href = safeHref(n.url);
        return href === null ? inlines(n.children) : [{ kind: 'link', href, children: inlines(n.children) }];
      }
      case 'image':
        return n.alt ? [{ kind: 'text', text: n.alt }] : [];
      default:
        return 'children' in n ? inlines(n.children as PhrasingContent[]) : [];
    }
  });
}

function blocks(nodes: readonly RootContent[]): Block[] {
  return nodes.flatMap((n): Block[] => {
    switch (n.type) {
      case 'heading':
        return [{ kind: 'heading', level: n.depth <= 2 ? 3 : 4, children: inlines(n.children) }];
      case 'paragraph': {
        const children = inlines(n.children);
        return children.length === 0 ? [] : [{ kind: 'paragraph', children }];
      }
      case 'list':
        return [{ kind: 'list', ordered: n.ordered === true, start: n.start ?? 1, items: n.children.map((item) => blocks(item.children)) }];
      case 'code':
        return [{ kind: 'code', text: n.value }];
      case 'thematicBreak':
        return [{ kind: 'rule' }];
      case 'blockquote':
        return blocks(n.children);
      default:
        return [];
    }
  });
}

/** parseMarkdown reads a markdown text into blocks: a heading is one or two levels under the panel holding it, raw HTML is left out, a picture is its words, and a link to anything but the web or the site is its words alone. */
export function parseMarkdown(md: string): Block[] {
  const root: Nodes = fromMarkdown(md);
  return root.type === 'root' ? blocks(root.children) : [];
}
