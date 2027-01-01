import { describe, expect, it } from 'vitest';
import { accountLanguageStep } from './account-language';

describe('accountLanguageStep', () => {
  it.each([
    ['saves a pick this browser has not saved yet', 'fr', 'zh-hans', true, 'zh-hans', { save: 'zh-Hans' }],
    ['saves a pick of English over the account’s French', 'fr', 'en', true, 'en', { save: 'en' }],
    ['only forgets the mark when the account already has the pick', 'fr', 'fr', true, 'fr', { save: null }],
    ['moves an English page to the account’s language', 'fr', null, false, 'en', { go: 'fr' }],
    ['moves a page this browser picked to the account’s newer language', 'zh-Hans', 'fr', false, 'fr', { go: 'zh-hans' }],
    ['moves a French page to the account’s English', 'en', 'fr', false, 'fr', { go: 'en' }],
    ['stays on a page already in the account’s language', 'fr', 'fr', false, 'fr', null],
    ['fills an empty account from this browser’s pick', null, 'fr', false, 'fr', { save: 'fr' }],
    ['does nothing with neither a pick nor a saved language', null, null, false, 'en', null],
  ] as const)('%s', (_, account, picked, unsaved, page, want) => {
    expect(accountLanguageStep(account, picked, unsaved, page)).toEqual(want);
  });
});
