/** A tournament's settings, each saved at once. */
import { Fragment, useState } from 'react';
import * as req from '../lib/admin-requests';
import type { AdminTournament, TournamentSettings } from '../lib/admin-api';
import { pickable, podiumOf, type Ruleset } from '../lib/rulesets';
import { PlacedRefusal, SaveWord } from './SaveBar';
import { useSave } from './useSave';
import {
  divisionList,
  divisionsChanged,
  divisionText,
  patchReady,
  pointsText,
  levelNamesPatch,
  scoringPatch,
  SETTINGS,
  settingBox,
  settingPatch,
  toggledCounts,
} from '../lib/tournament-page';
import AdminCard from './AdminCard';

/** SettingsCard switches a tournament's settings, saving each at once; a refusal shows under the setting refused. */
export default function SettingsCard({ t, rulesets, onChange }: { t: AdminTournament; rulesets: readonly Ruleset[]; onChange: (t: AdminTournament) => void }) {
  const saving = useSave();
  const podium = podiumOf(rulesets, t);
  const [name, setName] = useState(t.name);
  const [divisions, setDivisions] = useState(divisionText(t.top_divisions));
  const [points, setPoints] = useState({ 2: pointsText(t.points_2p), 3: pointsText(t.points_3p), 4: pointsText(t.points_4p) });
  const [levels, setLevels] = useState({ season_name: t.season_name, stage_name: t.stage_name });
  const scoring = scoringPatch(points, t);
  const levelChange = levelNamesPatch(levels, t);
  // Shows the change at once, and puts the tournament back if the API refuses it.
  const patch = async (change: Partial<AdminTournament> & TournamentSettings, at: string) => {
    onChange({ ...t, ...change });
    const r = await saving.run(() => req.send(req.setTournament(t.slug, change)), { done: 'Saved', at });
    if (!r?.ok) onChange(t);
  };
  const setCount = (n: number, on: boolean) => {
    const next = toggledCounts(t.rated_player_counts, n, on);
    if (next === null) saving.refuse('At least one player count stays rated; to rate none, untick Rated above.', 'rated counts');
    else void patch({ rated_player_counts: next }, 'rated counts');
  };
  return (
    <AdminCard id="settings-heading" title="Settings">
      <p className="muted">Changes save at once and are recorded with your name. Rating changes apply from the next engine run.</p>
      <div className="settings-list">
        {SETTINGS.map((s) => {
          const box = settingBox(s.key, t);
          return (
            <Fragment key={s.key}>
              <div className="setting">
                <input
                  id={`setting-${s.key}`}
                  type="checkbox"
                  checked={box.checked}
                  disabled={box.locked}
                  onChange={(e) => void patch(settingPatch(s.key, e.target.checked), s.key)}
                />
                <label htmlFor={`setting-${s.key}`}>
                  <strong>{s.label}</strong>
                  <span className="muted">
                    {' '}
                    · {s.hint}
                    {box.note !== '' && ` ${box.note}`}
                  </span>
                </label>
                <SaveWord save={saving} at={s.key} />
              </div>
              <PlacedRefusal save={saving} at={s.key} />
            </Fragment>
          );
        })}
        <fieldset className="setting-counts">
          <legend>
            <strong>Rated player counts</strong>
            <span className="muted"> · Only these games count towards ratings, from the next engine run</span>
          </legend>
          {[2, 3, 4].map((n) => (
            <label key={n}>
              <input
                id={`rated-count-${n}`}
                type="checkbox"
                checked={t.rated_player_counts.includes(n)}
                onChange={(e) => setCount(n, e.target.checked)}
              />{' '}
              {n}-player
            </label>
          ))}
          <SaveWord save={saving} at={'rated counts'} />
        </fieldset>
        <PlacedRefusal save={saving} at={'rated counts'} />
        <div className="setting">
          <label htmlFor="setting-name">
            <strong>Name</strong>
            <span className="muted"> · Display name on the site</span>
          </label>{' '}
          <input className="input-antique" id="setting-name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} />{' '}
          <button
            type="button"
            className="btn-antique"
            onClick={() => void patch({ name: name.trim() }, 'name')}
            disabled={name.trim() === '' || name.trim() === t.name}
          >
            Save
          </button>
          <SaveWord save={saving} at={'name'} />
        </div>
        <PlacedRefusal save={saving} at={'name'} />
        <div className="setting">
          <label htmlFor="setting-kind">
            <strong>Kind</strong>
            <span className="muted"> · League, Cup, or Ladder format</span>
          </label>{' '}
          <select className="input-antique" id="setting-kind" value={t.kind} onChange={(e) => void patch({ kind: e.target.value as AdminTournament['kind'] }, 'kind')}>
            <option value="league">League</option>
            <option value="cup">Cup</option>
            <option value="ladder">Ladder</option>
          </select>
          <SaveWord save={saving} at={'kind'} />
        </div>
        <PlacedRefusal save={saving} at={'kind'} />
        <div className="setting">
          <label htmlFor="setting-ruleset">
            <strong>Ruleset</strong>
            <span className="muted"> · How its podiums are worked out, from the next engine run; an admin adds and edits them under Rulesets</span>
          </label>{' '}
          <select
            className="input-antique"
            id="setting-ruleset"
            value={String(t.ruleset_id ?? 0)}
            onChange={(e) => void patch({ ruleset_id: Number(e.target.value) }, 'ruleset')}
          >
            {pickable(rulesets, 'None').map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
          <SaveWord save={saving} at={'ruleset'} />
        </div>
        <PlacedRefusal save={saving} at={'ruleset'} />
        <div className="setting">
          <label htmlFor="setting-points-tables">
            <strong>Points tables</strong>
            <span className="muted"> · Every player&apos;s points on its Season tables tab, for groups of three or more, from the next engine run; None hides them at once</span>
          </label>{' '}
          <select
            className="input-antique"
            id="setting-points-tables"
            value={t.points_tables}
            onChange={(e) => void patch({ points_tables: e.target.value as AdminTournament['points_tables'] }, 'points tables')}
          >
            <option value="none">None</option>
            <option value="groups">One for each group</option>
            <option value="season">One for a whole season</option>
          </select>
          <SaveWord save={saving} at={'points tables'} />
        </div>
        <PlacedRefusal save={saving} at={'points tables'} />
        {(podium === 'top_divisions' || (podium === undefined && t.kind === 'league')) && (
          <div className="setting">
            <label htmlFor="setting-top">
              <strong>Top divisions</strong>
              <span className="muted"> · Comma-separated; the champions table follows at once</span>
            </label>{' '}
            <input className="input-antique" id="setting-top" value={divisions} maxLength={300} onChange={(e) => setDivisions(e.target.value)} />{' '}
            <button
              type="button"
              className="btn-antique"
              onClick={() => void patch({ top_divisions: divisionList(divisions) }, 'top divisions')}
              disabled={!divisionsChanged(divisions, t.top_divisions)}
            >
              Save
            </button>
          </div>
        )}
        <SaveWord save={saving} at={'top divisions'} />
        <PlacedRefusal save={saving} at={'top divisions'} />
        <fieldset className="setting-counts">
          <legend>
            <strong>Points per place</strong>
            <span className="muted">
              {' '}
              · Best place first, such as 5-2-0; empty where it does not score that player count. Standings use them from the next engine run
            </span>
          </legend>
          {([2, 3, 4] as const).map((n) => (
            <label key={n}>
              {n}-player{' '}
              <input className="input-antique"
                id={`points-${n}`}
                value={points[n]}
                maxLength={40}
                onChange={(e) => setPoints({ ...points, [n]: e.target.value })}
              />
            </label>
          ))}{' '}
          <button
            type="button"
            className="btn-antique"
            onClick={() => {
              if (scoring !== null) void patch(scoring, 'points');
            }}
            disabled={!patchReady(scoring)}
          >
            Save
          </button>
          {scoring === null && <span className="muted"> One number per place, never higher for a worse place</span>}
          <SaveWord save={saving} at={'points'} />
        </fieldset>
        <PlacedRefusal save={saving} at={'points'} />
        <fieldset className="setting-counts">
          <legend>
            <strong>Words on its pages</strong>
            <span className="muted"> · What it calls a season and a stage, such as Edition or Round; empty for the defaults</span>
          </legend>
          <label>
            A season is called{' '}
            <input className="input-antique"
              id="level-season"
              value={levels.season_name}
              placeholder="Season"
              maxLength={32}
              onChange={(e) => setLevels({ ...levels, season_name: e.target.value })}
            />
          </label>
          <label>
            A stage is called{' '}
            <input className="input-antique"
              id="level-stage"
              value={levels.stage_name}
              placeholder="Stage"
              maxLength={32}
              onChange={(e) => setLevels({ ...levels, stage_name: e.target.value })}
            />
          </label>{' '}
          <button
            type="button"
            className="btn-antique"
            onClick={() => {
              if (levelChange !== null) void patch(levelChange, 'levels');
            }}
            disabled={!patchReady(levelChange)}
          >
            Save
          </button>
          <SaveWord save={saving} at={'levels'} />
        </fieldset>
        <PlacedRefusal save={saving} at={'levels'} />
      </div>
    </AdminCard>
  );
}
