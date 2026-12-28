import { describe, expect, it } from 'vitest';
import { parseMarkdown, type Block } from './markdown';

const text = (t: string) => ({ kind: 'text', text: t }) as const;

describe('parseMarkdown', () => {
  it.each<[string, string, Block[]]>([
    ['a paragraph', 'Five Swiss rounds.', [{ kind: 'paragraph', children: [text('Five Swiss rounds.')] }]],
    ['a heading, one level under the panel', '# Byes', [{ kind: 'heading', level: 3, children: [text('Byes')] }]],
    ['a deeper heading', '### Late byes', [{ kind: 'heading', level: 4, children: [text('Late byes')] }]],
    [
      'a list',
      '- Win: 1\n- Draw: ½',
      [{ kind: 'list', ordered: false, start: 1, items: [[{ kind: 'paragraph', children: [text('Win: 1')] }], [{ kind: 'paragraph', children: [text('Draw: ½')] }]] }],
    ],
    ['a numbered list from 3', '3. Buchholz', [{ kind: 'list', ordered: true, start: 3, items: [[{ kind: 'paragraph', children: [text('Buchholz')] }]] }]],
    [
      'bold and italic',
      '**Never** *late*',
      [{ kind: 'paragraph', children: [{ kind: 'strong', children: [text('Never')] }, text(' '), { kind: 'em', children: [text('late')] }] }],
    ],
    ['a rule', '---', [{ kind: 'rule' }]],
  ])('reads %s', (_name, md, want) => {
    expect(parseMarkdown(md)).toEqual(want);
  });

  it.each([
    ['a path on the site', '[the ratings](/ratings/faq/)', '/ratings/faq/'],
    ['a place on the page', '[byes](#byes)', '#byes'],
    ['an https address', '[CGE](https://boardgamecore.net/)', 'https://boardgamecore.net/'],
  ])('keeps a link to %s', (_name, md, href) => {
    expect(parseMarkdown(md)).toEqual([{ kind: 'paragraph', children: [{ kind: 'link', href, children: [text(md.slice(1, md.indexOf(']')))] }] }]);
  });

  it.each([
    ['a script address', '[click](javascript:alert(1))'],
    ['a data address', '[click](data:text/html,x)'],
    ['an address on another protocol', '[click](//evil.example/)'],
  ])('shows only the words of a link to %s', (_name, md) => {
    expect(parseMarkdown(md)).toEqual([{ kind: 'paragraph', children: [text('click')] }]);
  });

  it.each([
    ['a block of HTML', '<script>alert(1)</script>', []],
    ['HTML in a line', 'A <b>bold</b> word', [{ kind: 'paragraph', children: [text('A '), text('bold'), text(' word')] }]],
    ['a picture', '![a map](https://example.com/m.png)', [{ kind: 'paragraph', children: [text('a map')] }]],
  ])('never passes on %s', (_name, md, want) => {
    expect(parseMarkdown(md)).toEqual(want);
  });
});
