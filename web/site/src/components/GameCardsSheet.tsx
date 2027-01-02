/** Modal sheet for viewing and logging shared leaders and wonders per seat on a played game. */
import { useEffect, useRef, useState, type ClipboardEvent } from 'react';
import Sheet from '@ttac/shared/Sheet';
import { atLeast } from '@ttac/shared/roles';
import {
  gameCards,
  parseGameCards,
  saveCardSprites,
  saveGameCards,
  type CardSpriteInput,
  type DetectedIcon,
  type GameCards,
} from '@ttac/shared/ratings';
import { fetchMe, type Me } from '../lib/account';
import { draftFromSeats, logsCardsIn, payloadFromDrafts, toggleWonder, type SeatDraft } from '../lib/card-stats';
import { savedGeminiKey } from '../lib/gemini-key';
import { AGES, cardById, cardsFor, TTA_CARDS } from '../lib/tta-cards';
import './GameCardsSheet.css';

interface IconDraft {
  key: string;
  icon: DetectedIcon;
  cardId: string;
  learn: boolean;
}

interface Props {
  apiUrl: string;
  /** The fetch the game's cards are asked for with, as useFeature gives it. */
  fetchFn: typeof fetch;
  gameId: number;
  opener: HTMLElement;
  onClose: () => void;
  onSaved?: (hasCards: boolean) => void;
}

export default function GameCardsSheet({ apiUrl, fetchFn, gameId, opener, onClose, onSaved }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [game, setGame] = useState<GameCards | null>(null);
  const [drafts, setDrafts] = useState<SeatDraft[]>([]);
  const [iconDrafts, setIconDrafts] = useState<IconDraft[]>([]);
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const [parsing, setParsing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);

  const isAdmin = atLeast(me?.admin_role, 'admin');
  const canLog = game !== null && logsCardsIn(me, game.seats.map((seat) => seat.player));

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    fetchMe(apiUrl)
      .then((me) => {
        if (!cancelled) setMe(me);
      })
      .catch(() => {
        if (!cancelled) setMe(null);
      });
    gameCards(apiUrl, gameId, fetchFn)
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
  }, [apiUrl, fetchFn, gameId]);

  const setLeader = (seat: number, age: (typeof AGES)[number], id: string) => {
    setStatusMsg(null);
    setDrafts((prev) =>
      prev.map((d) => (d.seat === seat ? { ...d, leadersByAge: { ...d.leadersByAge, [age]: id } } : d)),
    );
    const ageIdx = AGES.indexOf(age);
    setIconDrafts((prev) => {
      const seatLeaders = prev.filter((x) => x.icon.seat === seat && x.icon.kind === 'leader');
      if (seatLeaders.length !== 4) return prev;
      return prev.map((x) =>
        x.icon.seat === seat && x.icon.kind === 'leader' && x.icon.index === ageIdx
          ? { ...x, cardId: id, learn: id !== '' }
          : x,
      );
    });
  };

  const setIconCard = (key: string, nextCardId: string) => {
    setStatusMsg(null);
    const target = iconDrafts.find((x) => x.key === key);
    if (!target) return;
    const prevCardId = target.cardId;
    setIconDrafts((prev) =>
      prev.map((x) => (x.key === key ? { ...x, cardId: nextCardId, learn: nextCardId !== '' } : x)),
    );
    if (target.icon.kind === 'leader') {
      const prevCard = prevCardId ? cardById(prevCardId) : undefined;
      const nextCard = nextCardId ? cardById(nextCardId) : undefined;
      setDrafts((prev) =>
        prev.map((d) => {
          if (d.seat !== target.icon.seat) return d;
          const leadersByAge = { ...d.leadersByAge };
          if (prevCard && leadersByAge[prevCard.age] === prevCard.id) {
            leadersByAge[prevCard.age] = '';
          }
          if (nextCard && nextCard.kind === 'leader') {
            leadersByAge[nextCard.age] = nextCard.id;
          }
          return { ...d, leadersByAge };
        }),
      );
    } else {
      setDrafts((prev) =>
        prev.map((d) => {
          if (d.seat !== target.icon.seat) return d;
          let wonders = prevCardId ? d.wonders.filter((w) => w !== prevCardId) : [...d.wonders];
          if (nextCardId && !wonders.includes(nextCardId)) {
            wonders = [...wonders, nextCardId];
          }
          return { ...d, wonders };
        }),
      );
    }
  };

  const toggleIconLearn = (key: string) => {
    setIconDrafts((prev) => prev.map((x) => (x.key === key ? { ...x, learn: !x.learn } : x)));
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
      const res = await parseGameCards(apiUrl, gameId, file.type, btoa(bin), savedGeminiKey() || undefined);
      const merged = game.seats.map((s) => {
        const hit = res.seats.find((x) => x.seat === s.seat);
        return hit ? { ...s, leaders: hit.leaders, wonders: hit.wonders } : s;
      });
      setDrafts(draftFromSeats(merged));
      const detected = (res.detected_icons ?? []).map((icon) => ({
        key: `${icon.seat}-${icon.kind}-${icon.index}`,
        icon,
        cardId: icon.card_id,
        learn: icon.signature.length > 0 && icon.card_id !== '' && icon.confidence < 0.85,
      }));
      setIconDrafts(detected);
      setStatusMsg('Auto-filled from screenshot — review the detected sprites below, fix any mismatch, and click Save cards to learn.');
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : 'Could not parse screenshot');
    } finally {
      setParsing(false);
    }
  };

  const onPaste = (e: ClipboardEvent<HTMLDivElement>) => {
    if (!canLog) return;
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
      const payload = payloadFromDrafts(drafts);
      await saveGameCards(apiUrl, gameId, payload);
      const toLearn: CardSpriteInput[] = iconDrafts
        .filter((d) => d.learn && d.cardId !== '' && d.icon.signature.length > 0)
        .slice(0, 40)
        .map((d) => ({
          card_id: d.cardId,
          kind: d.icon.kind,
          signature: d.icon.signature,
          thumbnail: d.icon.thumbnail,
        }));
      let learnedCount = 0;
      if (isAdmin && toLearn.length > 0) {
        const learned = await saveCardSprites(apiUrl, toLearn);
        learnedCount = learned.saved;
      }
      setStatusMsg(
        learnedCount > 0
          ? `Saved to shared game log (+${learnedCount} sprite${learnedCount === 1 ? '' : 's'} learned).`
          : 'Saved to shared game log.',
      );
      onSaved?.(payload.some((s) => s.leaders.length > 0 || s.wonders.length > 0));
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
          {game !== null && canLog && (
            <button type="button" className="btn-antique btn-primary" disabled={saving} onClick={onSave}>
              {saving ? 'Saving…' : 'Save cards'}
            </button>
          )}
        </>
      }
    >
      <div className="sheet-body gcs-body" onPaste={onPaste}>
        {game && canLog && (
          <div className="gcs-paste-bar">
            <span className="gcs-muted">
              {parsing
                ? 'Reading screenshot…'
                : 'Ctrl+V an Online Game Results screenshot here to auto-fill leaders and wonders.'}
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
                  {(() => {
                    const seatIcons = iconDrafts.filter((x) => x.icon.seat === s.seat);
                    if (seatIcons.length === 0) return null;
                    return (
                      <div className="gcs-detected">
                        <span className="gcs-wonder-age-label">
                          {isAdmin
                            ? 'Detected from screenshot (correct any mismatch to teach the parser on Save)'
                            : 'Detected from screenshot (correct any mismatch before you save)'}
                        </span>
                        <div className="gcs-detected-grid">
                          {seatIcons.map((item) => {
                            const options = TTA_CARDS.filter((c) => c.kind === item.icon.kind).sort((a, b) =>
                              a.name.localeCompare(b.name),
                            );
                            const pct = Math.round(item.icon.confidence * 100);
                            return (
                              <div key={item.key} className={`gcs-icon-card ${item.icon.source}`}>
                                <div className="gcs-icon-top">
                                  {item.icon.thumbnail && (
                                    <img
                                      className="gcs-icon-thumb"
                                      src={item.icon.thumbnail}
                                      alt={`${item.icon.kind} icon`}
                                    />
                                  )}
                                  <div className="gcs-icon-meta">
                                    <span className="gcs-icon-badge">
                                      {item.icon.kind === 'leader' ? 'Leader' : 'Wonder'} · {pct}%
                                    </span>
                                    {isAdmin && (
                                      <label className="gcs-learn-check">
                                        <input
                                          type="checkbox"
                                          checked={item.learn}
                                          disabled={item.cardId === '' || item.icon.signature.length === 0}
                                          onChange={() => toggleIconLearn(item.key)}
                                        />
                                        Learn
                                      </label>
                                    )}
                                  </div>
                                </div>
                                <select
                                  className="input-antique gcs-icon-select"
                                  value={item.cardId}
                                  aria-label={`Mapped ${item.icon.kind} for ${s.player}`}
                                  onChange={(e) => setIconCard(item.key, e.target.value)}
                                >
                                  <option value="">— Ignore / unknown —</option>
                                  {options.map((c) => (
                                    <option key={c.id} value={c.id}>
                                      [{c.age}] {c.name}
                                    </option>
                                  ))}
                                </select>
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    );
                  })()}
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
