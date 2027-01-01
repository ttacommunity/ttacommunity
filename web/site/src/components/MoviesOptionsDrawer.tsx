/** Options & filters drawer for the Movies page: creators, tags by kind, the game's tournament, season and stage, and up to four players. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { count } from '@ttac/shared/numbers';
import ToggleGroup from '@ttac/shared/ToggleGroup';
import {
  chosenCreators,
  everyVideo,
  maxPlayers,
  placeChoices,
  videoTagGroups,
  withCreators,
  withKindTags,
  withPlace,
  withPlayer,
  withoutPlayer,
  type MovieCreator,
  type MovieTournament,
  type MoviesView,
} from '../lib/movies';
import Chip from '@ttac/shared/Chip';
import { useMyPlayer } from './FindMe';
import PlayerSearch from './PlayerSearch';
import { OptionsPanel, OptionsSection } from './SideDrawer';
import usePlayerSearch from './usePlayerSearch';

interface Props {
  apiUrl: string;
  view: MoviesView;
  creators: readonly MovieCreator[];
  tournaments: readonly MovieTournament[];
  /** How many videos the choices show. */
  total: number;
  show: (next: MoviesView) => void;
  onReset: () => void;
  onClose: () => void;
}

/** MoviesOptionsDrawer chooses which videos the Movies page shows. */
export default function MoviesOptionsDrawer({ apiUrl, view, creators, tournaments, total, show, onReset, onClose }: Props) {
  const me = useMyPlayer(apiUrl);
  const players = usePlayerSearch(apiUrl, true);
  const places = placeChoices(tournaments, view);
  return (
    <OptionsPanel
      label={tr('Movies options')}
      onClose={onClose}
      reset={onReset}
      summary={
        <><Tr text="Videos: <1>{total}</1>" parts={[(words) => <strong>{words}</strong>]} values={{ total: count(total) }} /></>
      }
    >
      <OptionsSection icon="🏷️" title={tr('Tags')}>
        {videoTagGroups.map((g) => (
          <ToggleGroup
            key={g.kind}
            label={tr(g.kind)}
            all={tr(`Any ${g.kind.toLowerCase()}`)}
            noneMeansAll
            options={g.tags.map((t) => ({ value: t, label: tr(t) }))}
            chosen={new Set<string>(view.tags.filter((t) => g.tags.includes(t)))}
            onChange={(chosen) => show(withKindTags(view, g.tags, chosen))}
          />
        ))}
      </OptionsSection>
      <OptionsSection icon="🏆" title={tr('Tournament')} htmlFor="movies-tournament">
        <select className="input-antique" id="movies-tournament" value={view.tournament} onChange={(e) => show(withPlace(view, { tournament: e.target.value }))}>
          <option value="">{tr('All tournaments')}</option>
          {places.tournaments.map((t) => (
            <option key={t.value} value={t.value}>
              {t.label} ({count(t.videos)})
            </option>
          ))}
        </select>
      </OptionsSection>
      {places.seasons.length > 0 && (
        <OptionsSection icon="📅" title={tr('Season')} htmlFor="movies-season">
          <select className="input-antique" id="movies-season" value={view.season} onChange={(e) => show(withPlace(view, { season: e.target.value }))}>
            <option value="">{tr('All seasons')}</option>
            {places.seasons.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label} ({count(s.videos)})
              </option>
            ))}
          </select>
        </OptionsSection>
      )}
      {places.stages.length > 0 && (
        <OptionsSection icon="🎯" title={tr('Stage')} htmlFor="movies-stage">
          <select className="input-antique" id="movies-stage" value={view.stage} onChange={(e) => show(withPlace(view, { stage: e.target.value }))}>
            <option value="">{tr('All stages')}</option>
            {places.stages.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label} ({count(s.videos)})
              </option>
            ))}
          </select>
        </OptionsSection>
      )}
      <OptionsSection icon="👤" title={tr('Players (up to {count}, all in the game)', { count: maxPlayers })}>
        {view.players.length < maxPlayers && (
          <PlayerSearch players={players} value="" onSearch={(name) => show(withPlayer(view, name))} clearOnSearch id="movies-players" me={{ player: me, does: 'add', chosen: view.players }} />
        )}
        {view.players.map((name) => (
          <Chip key={name} removeLabel={tr('Remove {name}', { name })} onRemove={() => show(withoutPlayer(view, name))}>
            👤 {name}
          </Chip>
        ))}
      </OptionsSection>
      <OptionsSection icon="🎬" title={tr('Creator')}>
        <ToggleGroup
          label={tr('Creator')}
          all={tr('All creators ({count})', { count: count(everyVideo(creators)) })}
          noneMeansAll
          options={creators.map((c) => ({ value: c.channel_id, label: `${c.name} (${count(c.videos)})` }))}
          chosen={chosenCreators(view, creators)}
          onChange={(chosen) => show(withCreators(view, chosen))}
        />
      </OptionsSection>
    </OptionsPanel>
  );
}
