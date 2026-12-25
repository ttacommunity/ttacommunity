/** Each translated language's phrases, as the script its pages load before their islands. */
import type { APIRoute } from 'astro';
import { LANGUAGES } from '../../lib/languages';
import { phrasesFile, phrasesScript } from '../../lib/phrases';

export async function getStaticPaths() {
  const translated = LANGUAGES.filter((l) => l.path !== 'en');
  return Promise.all(translated.map(async (l) => ({ params: { file: await phrasesFile(l.code) }, props: { code: l.code } })));
}

export const GET: APIRoute<{ code: string }> = ({ props }) =>
  new Response(phrasesScript(props.code), { headers: { 'Content-Type': 'text/javascript; charset=utf-8' } });
