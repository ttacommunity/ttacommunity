import { describe, expect, it } from 'vitest';
import { feedbackPage, feedbackPreview, feedbackSection } from './feedback-admin';

describe('feedbackPage', () => {
  it.each([
    ['a page, on the site', '/ratings/', 'https://ttacommunity.org/ratings/'],
    ['no page', '', null],
  ])('%s', (_name, page, want) => {
    expect(feedbackPage('https://ttacommunity.org', page)).toBe(want);
  });
});

describe('feedbackSection', () => {
  it.each([
    ['a page deep in a section, its query and fragment dropped', '/ratings/players/x?y=1#h', '/ratings/'],
    ['a section without its slash', '/pulse?mode=1v1', '/pulse/'],
    ['the home page', '/', '/'],
    ['no page', '', ''],
  ])('%s', (_name, page, want) => {
    expect(feedbackSection(page)).toBe(want);
  });
});

describe('feedbackPreview', () => {
  it.each([
    ['a short message, whole', 'The board is blank', 'The board is blank'],
    ['a long one, cut at a word', 'word '.repeat(40).trim(), `${'word '.repeat(23).trim()}…`],
    ['its first line only', 'First line\nSecond line', 'First line…'],
  ])('%s', (_name, message, want) => {
    expect(feedbackPreview(message)).toBe(want);
  });
});
