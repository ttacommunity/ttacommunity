// @ts-check
import { defineConfig, envField } from 'astro/config';
import react from '@astrojs/react';
import mdx from '@astrojs/mdx';
import { unified } from '@astrojs/markdown-remark';
import remarkMath from 'remark-math';
import rehypeKatex from 'rehype-katex';
import translateDocuments from './scripts/translate-documents.mjs';

// Stylesheets are files, never inlined, so the CSP needs no 'unsafe-inline'.
export default defineConfig({
  // 127.0.0.1, as scripts/dev.sh asks: "localhost" can be IPv6 only.
  server: { port: 4321, host: '127.0.0.1' },
  integrations: [react(), mdx()],
  // Every page is built once more for each language, at /zh-hans/… and /fr/…, from the same file: a page has no copy
  // of its own there, so Astro falls back to the English page with the language set. src/lib/languages.ts lists them too.
  i18n: {
    defaultLocale: 'en',
    locales: ['en', { path: 'zh-hans', codes: ['zh-Hans'] }, 'fr'],
    fallback: { 'zh-hans': 'en', fr: 'en' },
    routing: { prefixDefaultLocale: false, fallbackType: 'rewrite' },
  },
  // Maths in Markdown is rendered at build, as MathML: no script, no inline styles for the CSP to allow.
  // Straight quotes, as upstream's Markdown renderer leaves them. No code highlighting: it colours with inline styles.
  markdown: {
    syntaxHighlight: false,
    processor: unified({
      smartypants: false,
      remarkPlugins: [remarkMath, translateDocuments],
      rehypePlugins: [[rehypeKatex, { output: 'mathml' }]],
    }),
  },
  build: { inlineStylesheets: 'never' },
  // Our scripts are files too, so editing one never changes the CSP's hashes.
  vite: { build: { assetsInlineLimit: (file) => (file.endsWith('.js') ? false : undefined) } },
  env: {
    schema: {
      // The public API the browser reads ratings from. The default is local development's.
      PUBLIC_API_URL: envField.string({ context: 'client', access: 'public', url: true, default: 'http://127.0.0.1:8080' }),
      // The admin site the header and home page link to. The default is local development's.
      PUBLIC_ADMIN_URL: envField.string({ context: 'client', access: 'public', url: true, default: 'http://127.0.0.1:4322' }),
      // The email form's Turnstile widget. The default is Cloudflare's test key, which passes every check; the api
      // refuses its tokens unless it runs for local development.
      PUBLIC_TURNSTILE_SITEKEY: envField.string({ context: 'client', access: 'public', default: '1x00000000000000000000AA' }),
    },
  },
});
