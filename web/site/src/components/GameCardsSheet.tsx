/** Modal sheet for viewing and logging shared leaders and wonders per seat on a played game. */
import { useEffect, useRef, useState, type ClipboardEvent } from 'react';
import Sheet from '@ttac/shared/Sheet';
import { gameCards, parseGameCards, saveGameCards, type GameCards } from '@ttac/shared/ratings';
import { draftFromSeats, payloadFromDrafts, toggleWonder, type SeatDraft } from '../lib/card-stats';
import { AGES, cardsFor } from '../lib/tta-cards';
import './GameCardsSheet.css';

interface Props {
  apiUrl: string;
  gameId: number;
  opener: HTMLElement;
  onClose: () => void;
}

const GEMINI_KEY_STORAGE = 'ttac_gemini_api_key';

function readStoredKey(): string {
  try {
    return window.localStorage.getItem(GEMINI_KEY_STORAGE) ?? '';
  } catch {
    return '';
  }
}

export default function GameCardsSheet({ apiUrl, gameId, opener, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [game, setGame] = useState<GameCards | null>(null);
  const [drafts, setDrafts] = useState<SeatDraft[]>([]);
  const [geminiKey, setGeminiKey] = useState<string>(readStoredKey);
  const [loading, setLoading] = useState(true);
  const [parsing, setParsing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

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
    setStatusMsg(null);
    setDrafts((prev) =>
      prev.map((d) => (d.seat === seat ? { ...d, leadersByAge: { ...d.leadersByAge, [age]: id } } : d)),
    );
  };

  const onToggleWonder = (seat: number, id: string) => {
    setStatusMsg(null);
    setDrafts((prev) => prev.map((d) => (d.seat === seat ? { ...d, wonders: toggleWonder(d.wonders, id) } : d)));
  };

  const parseFile = async (file: File) => {
    if (!game) return;
    if (file.type !== 'image/png' && file.type !== 'image/jpeg' && file.type !== 'image/webp') {
      setError('Unsupported image format (use PNG, JPEG, or WebP).');
      return;
    }
    setParsing(true);
    setError(null);
    setStatusMsg(null);
    try {
      const buf = await file.arrayBuffer();
      const bytes = new Uint8Array(buf);
      let bin = '';
      for (let i = 0; i < bytes.length; i += 0x8000) {
        bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
      }
      const res = await parseGameCards(apiUrl, gameId, file.type, btoa(bin), geminiKey.trim() || undefined);
      const merged = game.seats.map((s) => {
        const hit = res.seats.find((x) => x.seat === s.seat);
        return hit ? { ...s, leaders: hit.leaders, wonders: hit.wonders } : s;
      });
      setDrafts(draftFromSeats(merged));
      setStatusMsg('Auto-filled from screenshot — review and click Save cards.');
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : 'Could not parse screenshot');
    } finally {
      setParsing(false);
    }
  };

  const onPaste = (e: ClipboardEvent<HTMLDivElement>) => {
    const items = e.clipboardData?.items;
    if (!items) return;
    for (const item of items) {
      if (item.type.startsWith('image/')) {
        const file = item.getAsFile();
        if (file) {
          e.preventDefault();
          void parseFile(file);
          return;
        }
      }
    }
  };

  const onSave = async () => {
    setSaving(true);
    setError(null);
    setStatusMsg(null);
    try {
      await saveGameCards(apiUrl, gameId, payloadFromDrafts(drafts));
      setStatusMsg('Saved to shared game log.');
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
      <div className="sheet-body gcs-body" onPaste={onPaste}>
        {game && (
          <div className="gcs-paste-bar">
            <span className="gcs-muted">
              {parsing ? 'Parsing screenshot…' : 'Admins: Ctrl+V an Online Game Results screenshot anywhere here to auto-fill.'}
            </span>
            <label className="btn-antique btn-compact gcs-upload">
              Choose image
              <input
                type="file"
                accept="image/png,image/jpeg,image/webp"
                hidden
                disabled={parsing}
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) void parseFile(file);
                  e.target.value = '';
                }}
              />
            </label>
            <label className="gcs-key-row">
              <span className="gcs-muted">Gemini API key (stored only in this browser):</span>
              <input
                type="password"
                className="input-antique gcs-key-input"
                placeholder="Paste key from aistudio.google.com/apikey"
                value={geminiKey}
                onChange={(e) => {
                  const v = e.target.value;
                  setGeminiKey(v);
                  try {
                    if (v.trim()) window.localStorage.setItem(GEMINI_KEY_STORAGE, v.trim());
                    else window.localStorage.removeItem(GEMINI_KEY_STORAGE);
                  } catch {
                    // ignore storage errors
                  }
                }}
              />
            </label>
          </div>
        )}
        {loading && <p className="gcs-muted">Loading game seats…</p>}
        {error && <p className="gcs-error" role="alert">{error}</p>}
        {statusMsg && <p className="gcs-saved" role="status">{statusMsg}</p>}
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
