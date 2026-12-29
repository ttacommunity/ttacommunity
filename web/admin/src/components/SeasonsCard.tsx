/** A tournament's seasons: counts, settings, notes and podiums. */
import { useState, type SubmitEvent } from 'react';
import { useDialog } from '@ttac/shared/Dialog';
import { adminDownload } from '../lib/admin-api';
import * as req from '../lib/admin-requests';
import { saveFile } from '../lib/save-file';
import type { AdminTournament, AdminTournamentRow } from '../lib/admin-api';
import { pickable, podiumOf, type Ruleset } from '../lib/rulesets';
import { seasonSummary, stageRows } from '../lib/season-counts';
import { toggled } from '@ttac/shared/toggle';
import { fieldId, renamedFrom, seasonBox, seasonPointsShown, seasonResultsFileName } from '../lib/tournament-page';
import MoveSeasonButton from './MoveSeasonButton';
import NoteBox from './NoteBox';
import OrganiserBox from './OrganiserBox';
import PodiumBox from './PodiumBox';
import RenameForm from './RenameForm';
import SeasonPointsBox from './SeasonPointsBox';
import SortDateBox from './SortDateBox';
import StagesTable from './StagesTable';
import { counted } from '@ttac/shared/numbers';
import { PlacedRefusal, SaveWord } from './SaveBar';
import { useSave } from './useSave';
import { trackName } from '@ttac/shared/tracks';
import AdminCard from './AdminCard';

/** SeasonsCard lists a tournament's seasons with their counts, settings, notes and podiums, each season's stages on
 * demand, and adds or removes a season without games. */
export default function SeasonsCard({
  t,
  rulesets,
  all = [],
  onReload,
}: {
  t: AdminTournament;
  rulesets: readonly Ruleset[];
  all?: readonly AdminTournamentRow[];
  onReload: () => Promise<void>;
}) {
  const saving = useSave();
  const dialog = useDialog();
  const [shown, setShown] = useState<string[]>([]);
  const [renaming, setRenaming] = useState<string | null>(null);
  const toggle = (label: string) => setShown((s) => toggled(s, label));
  const [newSeason, setNewSeason] = useState('');
  const addSeason = async (e: SubmitEvent) => {
    e.preventDefault();
    const r = await saving.run(() => req.send(req.addSeason(t.slug, newSeason)), { done: 'Added', at: 'add season' });
    if (r?.ok) {
      setNewSeason('');
      await onReload();
    }
  };
  const setFlag = async (label: string, flag: req.SeasonFlag, on: boolean) => {
    const r = await saving.run(() => req.send(req.setSeasonFlag(t.slug, label, flag, on)), { done: 'Saved', at: `season ${label} ${flag}` });
    if (r?.ok) await onReload();
  };
  const setRuleset = async (label: string, ruleset: number) => {
    const r = await saving.run(() => req.send(req.setSeasonRuleset(t.slug, label, ruleset)), { done: 'Saved', at: `season ${label} ruleset` });
    if (r?.ok) await onReload();
  };
  const takeResults = async (label: string) => {
    const words = { done: 'Downloaded', working: 'Preparing the download…', at: `season ${label} results` };
    const r = await saving.run(() => adminDownload(req.seasonResultsPath(t.slug, label)), words);
    if (r?.ok) saveFile(r.data, seasonResultsFileName(t.name, t.season_name, label));
  };
  const removeSeason = async (label: string, opener: HTMLElement) => {
    const sure = await dialog.confirm({ heading: `Remove ${t.name} season ${label}?`, text: 'Its notes go with it.', action: 'Remove season', final: true }, opener);
    if (!sure) return;
    const r = await saving.run(() => req.send(req.removeSeason(t.slug, label)), { done: 'Removed', working: 'Removing…', at: `season ${label}` });
    if (r?.ok) await onReload();
  };
  return (
    <AdminCard id="seasons-heading" title="Seasons">
      {dialog.element}
      <form className="season-add" onSubmit={(e) => void addSeason(e)}>
        <label>
          Add a season with no games yet (its label as the site shows it, without "Season")
          <input className="input-antique" value={newSeason} maxLength={64} placeholder="e.g. 1 or 2023" onChange={(e) => setNewSeason(e.target.value)} />
        </label>
        <button type="submit" className="btn-antique" disabled={newSeason.trim() === ''}>
          Add season
        </button>
        <SaveWord save={saving} at="add season" />
      </form>
      <PlacedRefusal save={saving} at="add season" />
      {t.seasons.length === 0 && <p className="muted">No seasons yet.</p>}
      {t.seasons.map((se) => {
        const sum = seasonSummary(se);
        const rated = seasonBox(t.rated || t.superblitz_rated, se.rated);
        const community = seasonBox(t.community, se.in_community);
        return (
          <div key={se.label} className="season-notes">
            <h3>
              Season {se.label}
              {renamedFrom(se.label, se.original_name) !== null && (
                <span className="muted"> · imported as {renamedFrom(se.label, se.original_name)}</span>
              )}
            </h3>
            <p className="season-summary">
              <span className="muted">
                {counted(sum.stages, 'stage')} · {sum.players} players · {sum.games} games
              </span>{' '}
              {sum.stages > 0 && (
                <button type="button" className="btn-antique" aria-expanded={shown.includes(se.label)} onClick={() => toggle(se.label)}>
                  {shown.includes(se.label) ? 'Hide stages' : 'Show stages'}
                </button>
              )}{' '}
              {sum.games > 0 && (
                <button type="button" className="btn-antique" onClick={() => void takeResults(se.label)}>
                  Download results (CSV)
                </button>
              )}{' '}
              <button type="button" className="btn-antique" aria-expanded={renaming === se.label} onClick={() => setRenaming(renaming === se.label ? null : se.label)}>
                Rename season
              </button>{' '}
              <MoveSeasonButton fromSlug={t.slug} season={se.label} all={all} onReload={onReload} />{' '}
              <SaveWord save={saving} at={`season ${se.label} results`} />
            </p>
            <PlacedRefusal save={saving} at={`season ${se.label} results`} />
            {renaming === se.label && (
              <RenameForm
                kind="season"
                current={se.label}
                taken={t.seasons.map((o) => o.label)}
                rename={(name) => req.renameSeason(t.slug, se.label, name)}
                onDone={() => {
                  setRenaming(null);
                  void onReload();
                }}
              />
            )}
            {shown.includes(se.label) && <StagesTable slug={t.slug} season={se.label} rows={stageRows(se.stages)} all={se.stages} champions={t.season_champions} onReload={onReload} />}
            <label className="season-rated">
              <input
                id={fieldId('season-rated', se.label)}
                type="checkbox"
                checked={rated.checked}
                disabled={rated.locked}
                onChange={(e) => void setFlag(se.label, 'rated', e.target.checked)}
              />{' '}
              Counts towards ratings{' '}
              <span className="muted">
                {rated.locked
                  ? `(the tournament isn't rated: tick Rated (${trackName('community')}) or Rated (${trackName('superblitz')}) in its settings first)`
                  : '(from the next engine run; its games still show, marked not rated)'}
              </span>
              <SaveWord save={saving} at={`season ${se.label} rated`} />
            </label>
            <label className="season-rated">
              <input
                id={fieldId('season-champions', se.label)}
                type="checkbox"
                checked={se.in_champions}
                onChange={(e) => void setFlag(se.label, 'champions', e.target.checked)}
              />{' '}
              Winner listed among the champions <span className="muted">(such as the Hall of Fame's World Champions; untick a play-off)</span>
              <SaveWord save={saving} at={`season ${se.label} champions`} />
            </label>
            <label className="season-rated">
              <input
                id={fieldId('season-community', se.label)}
                type="checkbox"
                checked={community.checked}
                disabled={community.locked}
                onChange={(e) => void setFlag(se.label, 'community', e.target.checked)}
              />{' '}
              Counts in the community leaderboard{' '}
              <span className="muted">
                {community.locked
                  ? "(the tournament doesn't count: tick Community leaderboard in its settings first)"
                  : '(from the next engine run; untick a play-off that should not score)'}
              </span>
              <SaveWord save={saving} at={`season ${se.label} community`} />
            </label>
            <label className="season-rated">
              <input
                id={fieldId('season-here', se.label)}
                type="checkbox"
                checked={se.run_here}
                onChange={(e) => void setFlag(se.label, 'here', e.target.checked)}
              />{' '}
              Run on this site{' '}
              <span className="muted">(CGE only advertises it: its CGE page shows, but CGE's loads never add its stages, games or settings)</span>
              <SaveWord save={saving} at={`season ${se.label} here`} />
            </label>
            {!se.has_games && (
              <div className="season-empty">
                <span className="muted">No games recorded.</span>
                <button type="button" className="btn-antique" onClick={(e) => void removeSeason(se.label, e.currentTarget)}>
                  Remove season
                </button>
              </div>
            )}
            <PlacedRefusal save={saving} at={`season ${se.label} rated`} />
            <PlacedRefusal save={saving} at={`season ${se.label} champions`} />
            <PlacedRefusal save={saving} at={`season ${se.label} community`} />
            <PlacedRefusal save={saving} at={`season ${se.label} here`} />
            <SaveWord save={saving} at={`season ${se.label}`} />
            <PlacedRefusal save={saving} at={`season ${se.label}`} />
            <div className="setting">
              <label htmlFor={fieldId('season-ruleset', se.label)}>
                Ruleset <span className="muted">(only where this season&apos;s rules differ; its podium follows from the next engine run)</span>
              </label>{' '}
              <select
                className="input-antique"
                id={fieldId('season-ruleset', se.label)}
                value={String(se.ruleset_id ?? 0)}
                onChange={(e) => void setRuleset(se.label, Number(e.target.value))}
              >
                {pickable(rulesets, "The tournament's").map((c) => (
                  <option key={c.value} value={c.value}>
                    {c.label}
                  </option>
                ))}
              </select>
              <SaveWord save={saving} at={`season ${se.label} ruleset`} />
            </div>
            <PlacedRefusal save={saving} at={`season ${se.label} ruleset`} />
            {seasonPointsShown(t.kind, podiumOf(rulesets, t, se), se.label).map((setting) => (
              <SeasonPointsBox key={setting} slug={t.slug} season={se.label} setting={setting} initial={se[setting]} />
            ))}
            <SortDateBox slug={t.slug} season={se.label} initial={se.sort_date ?? ''} firstGame={se.first_game} />
            <OrganiserBox slug={t.slug} season={se.label} initial={se.organiser} cge={se.cge_organiser} />
            <NoteBox slug={t.slug} season={se.label} stage="" initial={se.note} />
            <PodiumBox
              slug={t.slug}
              season={se.label}
              saved={se.podium}
              savedNote={se.podium_note}
              suggested={se.suggested_podium}
              suggestedFrom={se.suggested_from}
              onReload={onReload}
            />
          </div>
        );
      })}
    </AdminCard>
  );
}
