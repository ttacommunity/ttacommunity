/** Modal sheet for viewing and logging shared leaders and wonders per seat on a played game. */
import { useEffect, useRef, useState } from 'react';
import Sheet from '@ttac/shared/Sheet';
import { gameCards, saveGameCards, type GameCards } from '@ttac/shared/ratings';
import { draftFromSeats, payloadFromDrafts, toggleWonder, type SeatDraft } from '../lib/card-stats';
import { AGES, cardsFor } from '../lib/tta-cards';
import './GameCardsSheet.css';

interface Props {
  apiUrl: string;
  gameId: number;
  opener: HTMLElement;
  onClose: () => void;
}

export default function GameCardsSheet({ apiUrl, gameId, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [game, setGame] = useState<GameCards | null>(null);
  const [drafts, setDrafts] = useState<SeatDraft[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [savedNotice, setSavedNotice] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    gameCards(apiUrl, gameId)
      .then((g) => {
        if (cancelled) return;
        setGame(g);
        setDrafts(draftFromSeats(g.seats));
        setLoading(false);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : 'Failed to load game cards');
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl, gameId]);

  const setLeader = (seat: number, age: (typeof AGES)[number], id: string) => {
    setSavedNotice(false);
    setDrafts((prev) =>
      prev.map((d) => (d.seat === seat ? { ...d, leadersByAge: { ...d.leadersByAge, [age]: id } } : d)),
    );
  };

  const onToggleWonder = (seat: number, id: string) => {
    setSavedNotice(false);
    setDrafts((prev) => prev.map((d) => (d.seat === seat ? { ...d, wonders: toggleWonder(d.wonders, id) } : d)));
  };

  const onSave = async () => {
    setSaving(true);
    setError(null);
    setSavedNotice(false);
    try {
      await saveGameCards(apiUrl, gameId, payloadFromDrafts(drafts));
      setSavedNotice(true);
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : 'Could not save game cards');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Sheet
      dialog={dialog}
      id={`game-cards-${gameId}`}
      title={game ? `${game.name} (${game.date})` : `Game #${gameId} — Leaders & Wonders`}
      opener={opener}
      onClose={onClose}
      holds="table"
      actions={
        <>
          <button type="button" className="btn-antique" onClick={() => dialog.current?.close()}>
            Close
          </button>
          {game !== null && (
            <button type="button" className="btn-antique btn-primary" disabled={saving} onClick={onSave}>
              {saving ? 'Saving…' : 'Save cards'}
            </button>
          )}
        </>
      }
    >
      <div className="sheet-body gcs-body">
        {loading && <p className="gcs-muted">Loading game seats…</p>}
        {error && <p className="gcs-error" role="alert">{error}</p>}
        {savedNotice && <p className="gcs-saved" role="status">Saved to shared game log.</p>}
        {game && (
          <div className="gcs-seats">
            {game.seats.map((s) => {
              const draft = drafts.find((d) => d.seat === s.seat);
              if (!draft) return null;
              return (
                <section key={s.seat} className="gcs-seat-card">
                  <header className="gcs-seat-head">
                    <strong>
                      Seat {s.seat}: {s.player}
                    </strong>
                    <span className="gcs-muted">
                      #{s.placement} · {Math.round(s.culture)} culture
                    </span>
                  </header>
                  <div className="gcs-leaders">
                    {AGES.map((age) => (
                      <label key={age} className="gcs-field">
                        <span>Age {age} Leader</span>
                        <select
                          className="input-antique"
                          value={draft.leadersByAge[age]}
                          onChange={(e) => setLeader(s.seat, age, e.target.value)}
                        >
                          <option value="">— None —</option>
                          {cardsFor('leader', age).map((c) => (
                            <option key={c.id} value={c.id}>
                              {c.name}
                            </option>
                          ))}
                        </select>
                      </label>
                    ))}
                  </div>
                  <div className="gcs-wonders">
                    {AGES.map((age) => (
                      <div key={age} className="gcs-wonder-age">
                        <span className="gcs-wonder-age-label">Age {age} Wonders</span>
                        <div className="gcs-wonder-chips">
                          {cardsFor('wonder', age).map((c) => {
                            const active = draft.wonders.includes(c.id);
                            return (
                              <button
                                key={c.id}
                                type="button"
                                className={active ? 'gcs-chip active' : 'gcs-chip'}
                                aria-pressed={active}
                                onClick={() => onToggleWonder(s.seat, c.id)}
                              >
                                {c.name}
                              </button>
                            );
                          })}
                        </div>
                      </div>
                    ))}
                  </div>
                </section>
              );
            })}
          </div>
        )}
      </div>
    </Sheet>
  );
}
