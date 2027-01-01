/** Modal dialog allowing users to customize their community pulse feed tournaments, divisions, and players. */
import { tr } from '@ttac/shared/i18n';
import Chip from '@ttac/shared/Chip';
import { useEffect, useRef, useState } from 'react';
import type { Load } from '@ttac/shared/load';
import type { FeedSettings, TournamentFeedFilter } from '../lib/feed-settings';
import { DEFAULT_FEED_SETTINGS, namedFromList, withPlayer, withTournamentRow, withoutPlayer } from '../lib/feed-settings';
import { divisionsToFetch, fetchTournamentDivisions, nextDivision, PREMIER_DIVISIONS } from '../lib/feed-data';
import { waitingText } from '../lib/waiting';
import { useMyPlayer } from './FindMe';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import Inset from '@ttac/shared/Inset';
import './FeedOptionsModal.css';

export interface AvailableTournament {
  slug: string;
  name: string;
}

interface FeedOptionsModalProps {
  apiUrl: string;
  runId: number;
  availableTournaments: Load<AvailableTournament[]>;
  searchPlayers: Load<SearchPlayer[]>;
  settings: FeedSettings;
  onSave: (nextSettings: FeedSettings) => void;
  opener: HTMLElement;
  onClose: () => void;
}

export default function FeedOptionsModal({
  apiUrl,
  runId,
  availableTournaments,
  searchPlayers,
  settings,
  onSave,
  opener,
  onClose,
}: FeedOptionsModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [staged, setStaged] = useState<FeedSettings>(settings);
  const [divisionsMap, setDivisionsMap] = useState<Record<string, string[]>>(PREMIER_DIVISIONS);
  const [divisionsState, setDivisionsState] = useState<Record<string, 'loading' | 'ready' | 'failed'>>({});
  const askedDivisions = useRef(new Set(Object.keys(PREMIER_DIVISIONS)));

  const tournamentList = availableTournaments.kind === 'ready' ? availableTournaments.data : [];
  const tournamentsWaiting = waitingText(availableTournaments, 'the tournaments to choose from');
  const playersWaiting = waitingText(searchPlayers, 'the players to choose from');

  // Every row is named as the tournament list names it, once that has loaded.
  useEffect(() => {
    if (availableTournaments.kind === 'ready') setStaged((prev) => ({ ...prev, tournaments: namedFromList(prev.tournaments, availableTournaments.data) }));
  }, [availableTournaments]);

  useEffect(() => {
    for (const slug of divisionsToFetch(staged.tournaments, askedDivisions.current)) {
      askedDivisions.current.add(slug);
      setDivisionsState((prev) => ({ ...prev, [slug]: 'loading' }));
      fetchTournamentDivisions(apiUrl, runId, slug).then(
        (groups) => {
          setDivisionsMap((prev) => ({ ...prev, [slug]: groups }));
          setDivisionsState((prev) => ({ ...prev, [slug]: 'ready' }));
        },
        () => setDivisionsState((prev) => ({ ...prev, [slug]: 'failed' })),
      );
    }
  }, [apiUrl, runId, staged.tournaments]);

  const addTournament = (slug: string) => {
    if (!slug) return;
    const tourney = tournamentList.find((t) => t.slug === slug);
    if (!tourney) return;

    const newEntry: TournamentFeedFilter = {
      slug: tourney.slug,
      name: tourney.name,
      division: nextDivision(slug, staged.tournaments, divisionsMap),
    };

    setStaged((prev) => ({
      ...prev,
      tournaments: withTournamentRow(prev.tournaments, newEntry),
    }));
  };

  const addDivision = (slug: string) => {
    addTournament(slug);
  };

  const removeTournament = (index: number) => {
    setStaged((prev) => ({
      ...prev,
      tournaments: prev.tournaments.filter((_, i) => i !== index),
    }));
  };

  const changeDivision = (index: number, division: string) => {
    setStaged((prev) => ({
      ...prev,
      tournaments: prev.tournaments.map((t, i) =>
        i === index ? { ...t, division } : t,
      ),
    }));
  };

  const me = useMyPlayer(apiUrl);
  const addPlayer = (name: string) => setStaged((prev) => withPlayer(prev, name));
  const removePlayer = (name: string) => setStaged((prev) => withoutPlayer(prev, name));

  const resetToPremier = () => {
    setStaged(DEFAULT_FEED_SETTINGS);
  };

  const clearAll = () => {
    setStaged({ tournaments: [], players: [] });
  };

  const handleApply = () => {
    onSave(staged);
    dialogRef.current?.close();
  };

  return (
    <Sheet
      dialog={dialogRef}
      id="feed-modal"
      title={
        <>
          <span>⚙️</span> {tr('Customize Community Feed')}
        </>
      }
      opener={opener}
      onClose={onClose}
      resets={
        <>
          <button type="button" className="btn-quiet" onClick={resetToPremier} title={tr('Preselect top divisions of IM, IC and RL')}>
            {tr('Reset to Premier')}
          </button>
          <button type="button" className="btn-quiet" onClick={clearAll} title={tr('Clear all filters')}>
            {tr('Clear filters')}
          </button>
        </>
      }
      actions={
        <>
          <button type="button" className="btn-quiet" onClick={() => dialogRef.current?.close()}>
            {tr('Cancel')}
          </button>
          <button type="button" className="btn-antique" onClick={handleApply}>
            {tr('Apply & Save')}
          </button>
        </>
      }
    >
      <div className="sheet-body">
        <p className="sheet-intro">
          {tr('Choose which tournaments and divisions appear in your Recent Matches feed, or highlight individual competitors.')}
        </p>

        <SheetSection title={`🏛️ ${tr('Tournaments & Divisions')}`} aside={tr('Premier circuits preselected')}>
          <div className="feed-tournaments-list">
            {staged.tournaments.length === 0 ? (
              <Inset form="line">{tr('No tournaments selected. Add one below or reset to premier.')}</Inset>
            ) : (
              staged.tournaments.map((t, idx) => {
                const divisions = divisionsMap[t.slug] || [];
                const state = divisionsState[t.slug];

                return (
                  <Inset key={`${t.slug}-${idx}`} form="row">
                    <span className="feed-tourney-name" title={t.name}>
                      {t.name}
                    </span>

                    <div className="feed-tourney-controls">
                      <select
                        className="input-antique feed-division-select"
                        value={t.division ?? ''}
                        onChange={(e) => changeDivision(idx, e.target.value)}
                        aria-label={tr('Division for {name}', { name: t.name })}
                      >
                        <option value="">{tr('All Divisions')}</option>
                        {divisions.map((d) => (
                          <option key={d} value={d}>
                            {d}
                          </option>
                        ))}
                        {t.division && !divisions.includes(t.division) && <option value={t.division}>{t.division}</option>}
                        {state === 'loading' && (
                          <option value="" disabled>
                            {tr('Loading divisions…')}
                          </option>
                        )}
                        {state === 'failed' && (
                          <option value="" disabled>
                            {tr('Divisions could not be loaded')}
                          </option>
                        )}
                      </select>

                      <button type="button" className="btn-antique" onClick={() => addDivision(t.slug)} title={tr('Add another division for {name}', { name: t.name })}>
                        + {tr('Division')}
                      </button>

                      <button
                        type="button"
                        className="btn-icon"
                        onClick={() => removeTournament(idx)}
                        title={tr('Remove {name}', { name: `${t.name}${t.division ? ` (${t.division})` : ''}` })}
                        aria-label={tr('Remove {name}', { name: `${t.name}${t.division ? ` (${t.division})` : ''}` })}
                      >
                        ✕
                      </button>
                    </div>
                  </Inset>
                );
              })
            )}

            {tournamentsWaiting !== null && (
              <Inset form="line" role="status">
                {tournamentsWaiting}
              </Inset>
            )}
            {tournamentList.length > 0 && (
              <select
                className="input-antique feed-add-tourney-select"
                value=""
                onChange={(e) => {
                  addTournament(e.target.value);
                  e.target.value = '';
                }}
                aria-label={tr('Add tournament to feed')}
              >
                <option value="" disabled>
                  + {tr('Add Tournament / Division to Feed…')}
                </option>
                {tournamentList.map((item) => (
                  <option key={item.slug} value={item.slug}>
                    {item.name}
                  </option>
                ))}
              </select>
            )}
          </div>
        </SheetSection>

        <SheetSection title={`👤 ${tr('Highlighted Competitors')}`} aside={tr('Optional player tracking')}>
          <div className="feed-players">
            {playersWaiting !== null && (
              <Inset form="line" role="status">
                {playersWaiting}
              </Inset>
            )}
            <PlayerSearch players={searchPlayers.kind === 'ready' ? searchPlayers.data : []} value="" onSearch={addPlayer} clearOnSearch me={{ player: me, does: 'add', chosen: staged.players }} />

            <div className="player-tags-container" aria-label={tr('Selected competitors')}>
              {staged.players.length === 0 ? (
                <Inset form="line">{tr('No specific players tracked.')}</Inset>
              ) : (
                staged.players.map((name) => (
                  <Chip key={name} removeLabel={tr('Remove {name}', { name })} onRemove={() => removePlayer(name)}>
                    {name}
                  </Chip>
                ))
              )}
            </div>
          </div>
        </SheetSection>
      </div>
    </Sheet>
  );
}
