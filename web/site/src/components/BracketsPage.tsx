/** The Brackets page: every tournament shown as a bracket, or one tournament's bracket (?t=, season ?s=, the player followed ?player=). */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useEffect, useState } from 'react';
import { blitzEditions, catalogue, catalogueTournament, currentRun } from '@ttac/shared/ratings';
import { bracketCard, bracketHref, bracketParams, openingSeason } from '../lib/bracket';
import { catalogueHref, entryRows, seasonName, shownName } from '../lib/catalogue-view';
import { cardView } from '../lib/tournament-card';
import BracketView from './BracketView';
import TournamentCard from './TournamentCard';
import Waiting from './Waiting';
import Message from './Message';
import { useFound } from './useLoad';
import PageHeader from '@ttac/shared/PageHeader';

/** BracketsPage shows the bracket the address names, or the list of every tournament shown as one. */
export default function BracketsPage({ apiUrl }: { apiUrl: string }) {
  const [asked] = useState(() => bracketParams(new URLSearchParams(window.location.search)));
  return asked.slug === null ? <BracketList apiUrl={apiUrl} /> : <TournamentBracket apiUrl={apiUrl} slug={asked.slug} asked={asked.season} player={asked.player} />;
}

function Missing() {
  return (
    <Message><Tr text="No tournament shown as a bracket has that name. <1>See every bracket</1>." parts={[(words) => <a href={bracketHref()}>{words}</a>]} /></Message>
  );
}

function BracketList({ apiUrl }: { apiUrl: string }) {
  const load = useFound('brackets', async () => {
    const [cat, blitz] = await Promise.all([currentRun(apiUrl).then((r) => catalogue(apiUrl, r.run_id)), blitzEditions(apiUrl)]);
    return { cat, editions: blitz.editions };
  });
  const brackets = load.kind === 'ready' ? load.data.cat.tournaments.filter((t) => t.bracket) : [];
  const editions = load.kind === 'ready' ? load.data.editions : [];
  return (
    <>
      <PageHeader
        title={tr('Brackets')}
        subtitle={tr('Tournaments played as a knockout, in groups or head-to-head matches, the best of each going through round by round to the final. Choose one to follow its bracket, and any player through it.')}
      />
      {load.kind !== 'ready' && <Waiting load={load} what="the brackets" />}
      {load.kind === 'ready' && brackets.length === 0 && <Message>{tr('No tournament is shown as a bracket yet.')}</Message>}
      {brackets.length > 0 && (
        <div className="series-grid">
          {brackets.map((t) => {
            const link = bracketCard(t.slug, editions);
            return <TournamentCard key={t.slug} href={link.href} name={shownName(t.name, t.rankings.length > 0)} card={cardView(t.card)} rows={entryRows(t)} cta={link.cta} />;
          })}
        </div>
      )}
    </>
  );
}

function TournamentBracket({ apiUrl, slug, asked, player }: { apiUrl: string; slug: string; asked: string | null; player: string }) {
  const load = useFound(slug, () => currentRun(apiUrl).then((r) => catalogueTournament(apiUrl, r.run_id, slug).then((t) => ({ run: r.run_id, t }))));
  const [season, setSeason] = useState<string | null>(null);
  const [named, setNamed] = useState(player); // whose road the address names
  useEffect(() => {
    if (load.kind === 'ready') setSeason(openingSeason(load.data.t.seasons, asked));
  }, [load, asked]);
  if (load.kind === 'missing') return <Missing />;
  if (load.kind !== 'ready') return <Waiting load={load} what="this bracket" />;
  const { run, t } = load.data;
  if (!t.bracket || season === null) return <Missing />;
  const pick = (next: string) => {
    setSeason(next);
    setNamed('');
    window.history.replaceState(null, '', bracketHref(slug, next));
  };
  const follow = (name: string) => {
    setNamed(name);
    window.history.replaceState(null, '', bracketHref(slug, season, name));
  };
  return (
    <>
      <PageHeader
        title={`${t.name} ${seasonName(season, t.season_name)}`}
        subtitle={
          <>
            <a href={catalogueHref(slug)}>{tr('The tournament: champions, rules and games')}</a> · <a href={bracketHref()}>{tr('Every bracket')}</a>
          </>
        }
      />
      <BracketView apiUrl={apiUrl} run={run} slug={slug} seasons={t.seasons} seasonWord={t.season_name} season={season} onSeason={pick} player={named} onPlayer={follow} />
    </>
  );
}
