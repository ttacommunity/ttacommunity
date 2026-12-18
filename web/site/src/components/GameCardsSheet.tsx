/** Modal sheet for viewing and logging shared leaders and wonders per seat on a played game. */
import { useEffect, useRef, useState, type ClipboardEvent } from 'react';
import Sheet from '@ttac/shared/Sheet';
import {
  gameCards,
  parseGameCards,
  saveCardSprites,
  saveGameCards,
  type DetectedIcon,
  type GameCards,
} from '@ttac/shared/ratings';
import { fetchMe } from '../lib/account';
import { draftFromSeats, payloadFromDrafts, toggleWonder, type SeatDraft } from '../lib/card-stats';
import { AGES, cardById, cardsFor } from '../lib/tta-cards';
import './GameCardsSheet.css';

interface LearnIcon extends DetectedIcon {
  learn: boolean;
}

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
  const [detectedIcons, setDetectedIcons] = useState<LearnIcon[]>([]);
  const [learnedCounts, setLearnedCounts] = useState<{ leaders: number; wonders: number } | null>(null);
  const [geminiKey] = useState<string>(readStoredKey);
  const [isAdmin, setIsAdmin] = useState(false);
  const [loading, setLoading] = useState(true);
  const [parsing, setParsing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    fetchMe(apiUrl)
      .then((me) => {
        if (!cancelled) setIsAdmin(me?.admin_role === 'admin');
      })
      .catch(() => {
        if (!cancelled) setIsAdmin(false);
      });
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
      setLearnedCounts({ leaders: res.learned_leaders, wonders: res.learned_wonders });
      setDetectedIcons(
        res.detected_icons.map((ic) => ({
          ...ic,
          learn: ic.source !== 'sprite' && ic.card_id !== '',
        })),
      );
      setStatusMsg(
        res.used_ai
          ? 'Auto-filled from screenshot — review AI guesses below and click Save cards to learn them.'
          : 'Matched locally from learned sprites (0 AI tokens) — review and click Save cards.',
      );
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : 'Could not parse screenshot');
    } finally {
      setParsing(false);
    }
  };

  const onPaste = (e: ClipboardEvent<HTMLDivElement>) => {
    if (!isAdmin) return;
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

  const onChangeDetectedCard = (iconIdx: number, nextCardId: string) => {
    setStatusMsg(null);
    const target = detectedIcons[iconIdx];
    if (!target) return;
    const prevCardId = target.card_id;
    setDetectedIcons((prev) =>
      prev.map((ic, i) => (i === iconIdx ? { ...ic, card_id: nextCardId, learn: nextCardId !== '' } : ic)),
    );
    setDrafts((prev) =>
      prev.map((d) => {
        if (d.seat !== target.seat) return d;
        if (target.kind === 'leader') {
          const nextByAge = { ...d.leadersByAge };
          if (prevCardId) {
            const oldCard = cardById(prevCardId);
            if (oldCard && nextByAge[oldCard.age] === prevCardId) {
              nextByAge[oldCard.age] = '';
            }
          }
          if (nextCardId) {
            const newCard = cardById(nextCardId);
            if (newCard) nextByAge[newCard.age] = nextCardId;
          }
          return { ...d, leadersByAge: nextByAge };
        }
        let nextWonders = d.wonders.filter((w) => w !== prevCardId);
        if (nextCardId && !nextWonders.includes(nextCardId)) {
          nextWonders = [...nextWonders, nextCardId];
        }
        return { ...d, wonders: nextWonders };
      }),
    );
  };

  const onToggleLearn = (iconIdx: number) => {
    setDetectedIcons((prev) => prev.map((ic, i) => (i === iconIdx ? { ...ic, learn: !ic.learn } : ic)));
  };

  const onSave = async () => {
    setSaving(true);
    setError(null);
    setStatusMsg(null);
    try {
      await saveGameCards(apiUrl, gameId, payloadFromDrafts(drafts));
      const toLearn = detectedIcons
        .filter((ic) => ic.learn && ic.card_id !== '' && ic.signature.length > 0)
        .map((ic) => ({
          card_id: ic.card_id,
          kind: ic.kind,
          signature: ic.signature,
          thumbnail: ic.thumbnail || undefined,
        }));
      if (isAdmin && toLearn.length > 0) {
        const res = await saveCardSprites(apiUrl, toLearn);
        setLearnedCounts({ leaders: res.learned_leaders, wonders: res.learned_wonders });
        setDetectedIcons((prev) => prev.map((ic) => (ic.learn && ic.card_id ? { ...ic, source: 'sprite', learn: false } : ic)));
        setStatusMsg(
          `Saved cards + learned ${res.saved} icon${res.saved === 1 ? '' : 's'} (${res.learned_leaders}/48 leaders · ${res.learned_wonders}/32 wonders).`,
        );
      } else {
        setStatusMsg('Saved to shared game log.');
      }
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
          {error && <span className="gcs-error" role="alert">{error}</span>}
          {!error && statusMsg && <span className="gcs-saved" role="status">{statusMsg}</span>}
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
        {game && isAdmin && (
          <div className="gcs-paste-bar">
            <span className="gcs-muted">
              {parsing ? (
                'Parsing screenshot…'
              ) : (
                <>
                  Admins: Ctrl+V an Online Game Results screenshot here to auto-fill.
                  {learnedCounts ? (
                    <>
                      {' '}
                      <a href="/ratings/cards/sprites/">
                        Learned: {learnedCounts.leaders}/48 leaders · {learnedCounts.wonders}/32 wonders
                      </a>
                    </>
                  ) : (
                    <>
                      {' '}
                      <a href="/ratings/cards/sprites/">Manage learned sprites</a>
                    </>
                  )}
                  {!geminiKey && (
                    <>
                      {' '}
                      <a href="/account/#sign-in">Set Gemini key in Account</a>
                    </>
                  )}
                </>
              )}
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
                  {detectedIcons.some((ic) => ic.seat === s.seat) && (
                    <div className="gcs-detected">
                      <span className="gcs-wonder-age-label">
                        Detected icons from screenshot (fix any wrong mapping before saving to teach it):
                      </span>
                      <div className="gcs-detected-grid">
                        {detectedIcons.map((ic, idx) => {
                          if (ic.seat !== s.seat) return null;
                          const badge =
                            ic.source === 'sprite'
                              ? `✓ ${Math.round(ic.confidence * 100)}%`
                              : ic.source === 'ai'
                                ? 'AI guess'
                                : 'Unknown';
                          return (
                            <div key={`${ic.kind}-${ic.index}`} className={`gcs-icon-card ${ic.source}`}>
                              <div className="gcs-icon-top">
                                {ic.thumbnail && (
                                  <img
                                    src={ic.thumbnail}
                                    alt={`${ic.kind} ${ic.index + 1}`}
                                    className="gcs-icon-thumb"
                                    width={44}
                                    height={44}
                                  />
                                )}
                                <div className="gcs-icon-meta">
                                  <span className="gcs-icon-badge">{badge}</span>
                                  <label className="gcs-learn-check">
                                    <input
                                      type="checkbox"
                                      checked={ic.learn}
                                      disabled={!ic.card_id}
                                      onChange={() => onToggleLearn(idx)}
                                    />
                                    <span>Learn</span>
                                  </label>
                                </div>
                              </div>
                              <select
                                className="input-antique gcs-icon-select"
                                aria-label={`Seat ${s.seat} detected ${ic.kind} ${ic.index + 1}`}
                                value={ic.card_id}
                                onChange={(e) => onChangeDetectedCard(idx, e.target.value)}
                              >
                                <option value="">— Ignore / None —</option>
                                {AGES.map((age) => (
                                  <optgroup key={age} label={`Age ${age}`}>
                                    {cardsFor(ic.kind, age).map((c) => (
                                      <option key={c.id} value={c.id}>
                                        {c.name}
                                      </option>
                                    ))}
                                  </optgroup>
                                ))}
                              </select>
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  )}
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
