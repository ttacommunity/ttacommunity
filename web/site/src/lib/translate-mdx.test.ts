import { describe, expect, it, vi } from 'vitest';
import { translateMdx, type Node } from './translate-mdx';

const text = (value: string): Node => ({ type: 'text', value });
const el = (type: string, ...children: Node[]): Node => ({ type, children });
const jsx = (name: string, attributes: Node[], ...children: Node[]): Node => ({ type: 'mdxJsxFlowElement', name, attributes, children });
const math = (value: string): Node => ({ type: 'inlineMath', value, data: { hName: 'code' } });
const root = (...children: Node[]): Node => ({ type: 'root', children });

/** french is what the tree reads in French after the phrases are put in: text, with a node's kind around what is inside it. */
function french(tree: Node, phrases: Record<string, string>, missing = vi.fn()): string {
  translateMdx({ fr: phrases }, missing)(tree);
  const read = (n: Node): string => {
    if (n.name === 'Lang') return n.attributes?.[0]?.value === 'fr' ? (n.children ?? []).map(read).join('') : '';
    if (n.type === 'text') return n.value as string;
    if (n.type === 'inlineMath') return `$${n.value as string}$`;
    const inside = n.type === 'inlineCode' ? (n.value as string) : (n.children ?? []).map(read).join('');
    return n.type === 'root' ? inside : `[${n.name ?? n.type} ${inside}]`;
  };
  return read(tree);
}

describe('translateMdx', () => {
  it.each([
    ['a paragraph', root(el('paragraph', text('Good\n  day'))), { 'Good day': 'Bonjour' }, '[paragraph Bonjour]'],
    [
      'bold words, moved within the sentence',
      root(el('paragraph', text('A '), el('strong', text('red')), text(' car'))),
      { 'A <1>red</1> car': 'Une voiture <1>rouge</1>' },
      '[paragraph Une voiture [strong rouge]]',
    ],
    [
      'a mark inside a mark',
      root(el('paragraph', el('strong', text('See '), el('emphasis', text('this'))), text(' now'))),
      { '<1>See <2>this</2></1> now': '<1>Voir <2>ceci</2></1> maintenant' },
      '[paragraph [strong Voir [emphasis ceci]] maintenant]',
    ],
    ['a formula, kept', root(el('paragraph', text('If '), math('x_1'), text(' wins'))), { 'If $x_1$ wins': 'Si $x_1$ gagne' }, '[paragraph Si $x_1$ gagne]'],
    ['code', root(el('paragraph', { type: 'inlineCode', value: 'off' }, text(' mode'))), { '<1>off</1> mode': 'mode <1>off</1>' }, '[paragraph mode [inlineCode off]]'],
    [
      'a figure filled in later',
      root(el('paragraph', jsx('FaqFigure', [{ type: 'mdxJsxAttribute', name: 'name', value: 'run.games' }]), text(' games'))),
      { '{run.games} games': '{run.games} parties' },
      '[paragraph [FaqFigure ] parties]',
    ],
    [
      'the parts either side of a line break',
      root(jsx('p', [], text('One'), jsx('br', []), text('Two'))),
      { One: 'Un', Two: 'Deux' },
      '[p Un[br ]Deux]',
    ],
    [
      'a line that is all bold, by its words',
      root(el('paragraph', el('strong', text('One')))),
      { One: 'Un' },
      '[paragraph [strong Un]]',
    ],
    [
      'two marks side by side, each on its own',
      root(el('paragraph', el('strong', text('One')), text(' '), el('emphasis', text('Two')))),
      { One: 'Un', Two: 'Deux' },
      '[paragraph [strong Un] [emphasis Deux]]',
    ],
    [
      'a phrase whose marks are listed under other numbers',
      root(el('paragraph', el('strong', text('One')), text(' or '), el('emphasis', text('two')))),
      { '<3>One</3> or <4>two</4>': '<4>Deux</4> ou <3>un</3>' },
      '[paragraph [emphasis Deux] ou [strong un]]',
    ],
    [
      'a line break inside bold words, as a space',
      root(el('paragraph', el('strong', text('One'), jsx('br', []), text('two')))),
      { 'One two': 'Un deux' },
      '[paragraph [strong Un deux]]',
    ],
    ['each cell of a table', root(jsx('tr', [], jsx('td', [], text('Win')), jsx('td', [], text('Loss')))), { Win: 'Victoire', Loss: 'Défaite' }, '[tr [td Victoire][td Défaite]]'],
  ])('puts in %s', (_, tree, phrases, want) => {
    expect(french(tree, phrases)).toBe(want);
  });

  it('keeps the English beside it', () => {
    const tree = root(el('paragraph', text('Good day')));
    translateMdx({ fr: { 'Good day': 'Bonjour' } })(tree);
    const [english] = tree.children?.[0]?.children ?? [];
    expect(english).toMatchObject({ name: 'Lang', attributes: [{ name: 'is', value: 'en' }], children: [text('Good day')] });
  });

  it('leaves a paragraph without a translation as it was, and says so', () => {
    const tree = root(el('paragraph', text('Good day')));
    const missing = vi.fn();
    translateMdx({ fr: {} }, missing)(tree);
    expect(tree).toEqual(root(el('paragraph', text('Good day'))));
    expect(missing).toHaveBeenCalledWith('Good day');
  });

  it('says nothing of a paragraph that is only a formula', () => {
    const missing = vi.fn();
    translateMdx({ fr: {} }, missing)(root(el('paragraph', math('x = \\text{win}'))));
    expect(missing).not.toHaveBeenCalled();
  });

  it("has a component's title written in the page's language", () => {
    const panel = jsx('Panel', [{ type: 'mdxJsxAttribute', name: 'title', value: 'Why?' }, { type: 'mdxJsxAttribute', name: 'id', value: 'why' }]);
    translateMdx({ fr: { 'Why?': 'Pourquoi ?' } })(root(panel));
    expect(panel.attributes?.map((a) => (typeof a.value === 'string' ? a.value : (a.value as Node).value))).toEqual(['props.tr("Why?")', 'why']);
  });

  it("keeps a heading's address in English", () => {
    const heading = el('heading', text('1. Win & lose'));
    translateMdx({ fr: { '1. Win & lose': '1. Gagner et perdre' } })(root(heading));
    expect(heading.data).toEqual({ hProperties: { id: '1-win--lose' } });
  });
});
