/** Puts the translations of a document (MDX) beside its English when the site is built: each paragraph, heading and cell holds every language, and Lang.astro shows the page's. */

/** A node of a Markdown tree, as remark makes them. */
export interface Node {
  type: string;
  name?: string | null;
  value?: unknown;
  children?: Node[];
  attributes?: Node[];
  data?: Record<string, unknown>;
}

const INLINE = new Set(['text', 'strong', 'emphasis', 'link', 'inlineCode', 'inlineMath', 'mdxTextExpression', 'break', 'delete']);
const INLINE_TAGS = new Set(['strong', 'em', 'span', 'code', 'a', 'b', 'i', 'sub', 'sup', 'br', 'FaqFigure']);
/** The attributes whose text a reader sees or hears. */
const SPOKEN = new Set(['title', 'subtitle', 'label', 'caption', 'alt', 'summary', 'fallback']);

const isJsx = (n: Node) => n.type.startsWith('mdxJsx');
const isInline = (n: Node) => INLINE.has(n.type) || (isJsx(n) && INLINE_TAGS.has(n.name ?? ''));
const isBreak = (n: Node) => n.type === 'break' || n.name === 'br';
const isMark = (n: Node) => isInline(n) && !['text', 'inlineMath', 'mdxTextExpression'].includes(n.type) && n.name !== 'FaqFigure' && !isBreak(n);
const attribute = (n: Node, name: string) => n.attributes?.find((a) => a.name === name)?.value;
/** hasWords says whether a phrase has anything to translate beside its formulas, marks and figures. */
const hasWords = (phrase: string) => /[A-Za-z]{2}/.test(phrase.replace(/\$[^$]+\$|<\/?\d+>|\{[^}]*\}/g, ''));

/** A run of text and inline nodes as the lists have it: its phrase, and the nodes its marks, formulas and figures stand for. */
interface Run {
  phrase: string;
  parts: Map<string, Node>;
}

/** readRun writes nodes as a phrase: <1>…</1> around what the first inline node holds, $…$ for a formula, {name} for a figure. */
function readRun(nodes: readonly Node[]): Run {
  const parts = new Map<string, Node>();
  let marks = 0;
  const keep = (key: string, n: Node) => {
    parts.set(key, n);
    return key;
  };
  const read = (n: Node): string => {
    if (n.type === 'text') return String(n.value);
    if (n.type === 'inlineMath') return keep(`$${String(n.value)}$`.replace(/\s+/g, ' '), n);
    if (isBreak(n)) return ' ';
    if (n.type === 'mdxTextExpression') return String(n.value).trim().startsWith('/*') ? '' : keep(`{${String(n.value)}}`, n);
    if (n.name === 'FaqFigure') return keep(`{${String(attribute(n, 'name'))}}`, n);
    if (n.type === 'paragraph') return (n.children ?? []).map(read).join('');
    const mark = String(++marks);
    parts.set(mark, n);
    return `<${mark}>${n.type === 'inlineCode' ? String(n.value) : (n.children ?? []).map(read).join('')}</${mark}>`;
  };
  return { phrase: nodes.map(read).join('').replace(/\s+/g, ' ').trim(), parts };
}

/** writeRun is a translated phrase as nodes, each mark, formula and figure a copy of the English one. */
function writeRun(phrase: string, parts: Run['parts']): Node[] {
  const out: Node[] = [];
  let at = 0;
  for (const m of phrase.matchAll(/<(\d+)>([\s\S]*?)<\/\1>|\$[^$]+\$|\{[^}]*\}/g)) {
    const node = parts.get(m[1] ?? m[0]);
    if (node === undefined) continue;
    if (m.index > at) out.push({ type: 'text', value: phrase.slice(at, m.index) });
    at = m.index + m[0].length;
    if (m[1] === undefined) out.push(structuredClone(node));
    else if (node.type === 'inlineCode') out.push({ ...node, value: m[2] });
    else out.push({ ...node, children: writeRun(m[2] ?? '', parts) });
  }
  if (at < phrase.length) out.push({ type: 'text', value: phrase.slice(at) });
  return out;
}

const lang = (code: string, children: Node[]): Node => ({
  type: 'mdxJsxTextElement',
  name: 'Lang',
  attributes: [{ type: 'mdxJsxAttribute', name: 'is', value: code }],
  children,
});

/** spoken is an attribute's text as the expression props.tr("…"), which the page gives its translator. */
function spoken(english: string): Node {
  const expression = {
    type: 'CallExpression',
    optional: false,
    callee: { type: 'MemberExpression', computed: false, optional: false, object: { type: 'Identifier', name: 'props' }, property: { type: 'Identifier', name: 'tr' } },
    arguments: [{ type: 'Literal', value: english, raw: JSON.stringify(english) }],
  };
  return {
    type: 'mdxJsxAttributeValueExpression',
    value: `props.tr(${JSON.stringify(english)})`,
    data: { estree: { type: 'Program', sourceType: 'module', comments: [], body: [{ type: 'ExpressionStatement', expression }] } },
  };
}

/** slug is the address Astro gives a heading, from its English. */
const slug = (phrase: string) =>
  phrase
    .replace(/<\/?\d+>/g, '')
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .replace(/ /g, '-');

/** inOrder numbers a phrase's marks as they come in the English, and its translation's alike: the lists number some from the middle of a longer text. */
function inOrder(english: string, translation: string): [string, string] {
  const marks = [...new Set([...english.matchAll(/<(\d+)>/g)].map((m) => m[1]))];
  const number = (s: string) => s.replace(/<(\/?)(\d+)>/g, (all, end: string, n: string) => (marks.includes(n) ? `<${end}${marks.indexOf(n) + 1}>` : all));
  return [number(english), number(translation)];
}

/** translateMdx is the remark plugin: languages are their phrases by code, and missing hears each text no language has. A page gives such a document tr and Lang. */
export function translateMdx(languages: Readonly<Record<string, Readonly<Record<string, string>>>>, missing: (phrase: string) => void = () => {}) {
  const listed = Object.entries(languages).map(([code, phrases]) => [code, new Map(Object.entries(phrases).map(([english, text]) => inOrder(english, text)))] as const);
  const translations = (phrase: string) => listed.flatMap(([code, phrases]) => {
    const text = phrases.get(phrase);
    return text ? [[code, text] as const] : [];
  });

  /** inLanguages is a run in every language that has it, or as it was. */
  const inLanguages = (nodes: Node[]): Node[] => {
    // Marks with no words between them, such as a line all in bold, are listed by what is in each.
    if (nodes.every((n) => (n.type === 'text' ? String(n.value).trim() === '' : isMark(n)))) {
      for (const n of nodes) if (n.children) n.children = inLanguages(n.children);
      return nodes;
    }
    const { phrase, parts } = readRun(nodes);
    if (!hasWords(phrase)) return nodes;
    const found = translations(phrase);
    if (found.length === 0) {
      missing(phrase);
      return nodes;
    }
    const all = nodes.map((n) => (n.type === 'text' ? String(n.value) : 'x')).join('');
    const pad = (s: RegExp): Node[] => (s.test(all) ? [{ type: 'text', value: ' ' }] : []);
    const translated = new Set(found.map(([code]) => code));
    const english = ['en', ...Object.keys(languages).filter((code) => !translated.has(code))].join(' ');
    return [lang(english, nodes), ...found.map(([code, text]) => lang(code, [...pad(/^\s/), ...writeRun(text, parts), ...pad(/\s$/)]))];
  };

  /** cut translates the runs of inline nodes among children, split at line breaks, and walks into the rest. */
  const cut = (children: Node[]): Node[] => {
    const out: Node[] = [];
    let run: Node[] = [];
    const end = () => {
      if (run.length > 0) out.push(...inLanguages(run));
      run = [];
    };
    for (const c of children) {
      if (isInline(c) && !isBreak(c)) run.push(c);
      else {
        end();
        walk(c);
        out.push(c);
      }
    }
    end();
    return out;
  };

  const walk = (n: Node): void => {
    if (n.type === 'math' || n.type === 'mdxjsEsm' || n.type === 'mdxFlowExpression') return;
    speak(n);
    if (n.type === 'heading') n.data = { ...n.data, hProperties: { id: slug(readRun(n.children ?? []).phrase) } };
    if (n.children) n.children = cut(n.children);
  };

  /** speak has a node's attributes written in the page's language, and those of the inline nodes in it. */
  const speak = (n: Node): void => {
    for (const a of n.attributes ?? []) {
      if (!SPOKEN.has(a.name ?? '') || typeof a.value !== 'string' || !hasWords(a.value)) continue;
      if (translations(a.value).length === 0) missing(a.value);
      a.value = spoken(a.value);
    }
    for (const c of n.children ?? []) if (isInline(c)) speak(c);
  };

  return (tree: Node): void => walk(tree);
}
