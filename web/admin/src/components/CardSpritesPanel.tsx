/** Admin panel showing built-in and learned leader/wonder icon sprite mappings with drag-and-drop reassignment. */
import { useEffect, useMemo, useState, type DragEvent } from 'react';
import type { components } from '@ttac/shared/api';
import { AGES, TTA_CARDS, type CardAge, type CardKind, type TtaCard } from '@ttac/shared/tta-cards';
import * as req from '../lib/admin-requests';
import { LoadNotice } from './Notice';
import './CardSpritesPanel.css';

type Schemas = components['schemas'];
type BakedSprite = Schemas['BakedCardSpriteItem'];
type LearnedSprite = Schemas['CardSpriteItem'];
type SpritesResponse = Schemas['AdminCardSpritesResponse'];

export default function CardSpritesPanel() {
  const [baked, setBaked] = useState<BakedSprite[]>([]);
  const [sprites, setSprites] = useState<LearnedSprite[]>([]);
  const [counts, setCounts] = useState({ leaders: 0, wonders: 0 });
  const [kindFilter, setKindFilter] = useState<'' | CardKind>('');
  const [ageFilter, setAgeFilter] = useState<'' | CardAge>('');
  const [sourceFilter, setSourceFilter] = useState<'all' | 'learned' | 'baked'>('all');
  const [search, setSearch] = useState('');
  const [dragSpriteId, setDragSpriteId] = useState<number | null>(null);
  const [dropCardId, setDropCardId] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void req.send<SpritesResponse>(req.cardSprites).then((res) => {
      if (cancelled) return;
      if (!res.ok) {
        setError(res.message);
        setLoading(false);
        return;
      }
      setBaked(res.data.baked);
      setSprites(res.data.sprites);
      setCounts({ leaders: res.data.learned_leaders, wonders: res.data.learned_wonders });
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const bakedByCard = useMemo(() => {
    const map = new Map<string, BakedSprite[]>();
    for (const sp of baked) {
      const list = map.get(sp.card_id);
      if (list) list.push(sp);
      else map.set(sp.card_id, [sp]);
    }
    return map;
  }, [baked]);

  const learnedByCard = useMemo(() => {
    const map = new Map<string, LearnedSprite[]>();
    for (const sp of sprites) {
      const list = map.get(sp.card_id);
      if (list) list.push(sp);
      else map.set(sp.card_id, [sp]);
    }
    return map;
  }, [sprites]);

  const groups = useMemo(() => {
    const q = search.trim().toLowerCase();
    const out: { age: CardAge; kind: CardKind; cards: TtaCard[] }[] = [];
    const kinds: CardKind[] = kindFilter ? [kindFilter] : ['leader', 'wonder'];
    const ages: CardAge[] = ageFilter ? [ageFilter] : [...AGES];
    for (const age of ages) {
      for (const kind of kinds) {
        const cards = TTA_CARDS.filter((c) => {
          if (c.age !== age || c.kind !== kind) return false;
          if (q && !c.name.toLowerCase().includes(q) && !c.id.includes(q)) return false;
          if (sourceFilter === 'learned' && (learnedByCard.get(c.id)?.length ?? 0) === 0) return false;
          if (sourceFilter === 'baked' && (bakedByCard.get(c.id)?.length ?? 0) === 0) return false;
          return true;
        }).sort((a, b) => a.name.localeCompare(b.name));
        if (cards.length > 0) out.push({ age, kind, cards });
      }
    }
    return out;
  }, [kindFilter, ageFilter, sourceFilter, search, bakedByCard, learnedByCard]);

  const moveSprite = async (spriteId: number, targetCardId: string) => {
    const current = sprites.find((s) => s.sprite_id === spriteId);
    if (!current || current.card_id === targetCardId) return;
    const prev = sprites;
    setError(null);
    setNotice(null);
    setSprites((list) => list.map((s) => (s.sprite_id === spriteId ? { ...s, card_id: targetCardId } : s)));
    const res = await req.send<Schemas['UpdateCardSpriteResponse']>(req.updateCardSprite(spriteId, targetCardId));
    if (!res.ok) {
      setSprites(prev);
      setError(res.message);
      return;
    }
    setSprites((list) => list.map((s) => (s.sprite_id === spriteId ? res.data.sprite : s)));
    setCounts({ leaders: res.data.learned_leaders, wonders: res.data.learned_wonders });
    const targetName = TTA_CARDS.find((c) => c.id === targetCardId)?.name ?? targetCardId;
    setNotice(`Moved learned sprite #${spriteId} to ${targetName}.`);
  };

  const removeSprite = async (spriteId: number) => {
    const prev = sprites;
    setError(null);
    setNotice(null);
    setSprites((list) => list.filter((s) => s.sprite_id !== spriteId));
    const res = await req.send<Schemas['DeleteCardSpriteResponse']>(req.deleteCardSprite(spriteId));
    if (!res.ok) {
      setSprites(prev);
      setError(res.message);
      return;
    }
    setCounts({ leaders: res.data.learned_leaders, wonders: res.data.learned_wonders });
    setNotice(`Deleted learned sprite #${spriteId}.`);
  };

  const onDragStart = (e: DragEvent<HTMLDivElement>, spriteId: number) => {
    setDragSpriteId(spriteId);
    e.dataTransfer.setData('text/plain', String(spriteId));
    e.dataTransfer.effectAllowed = 'move';
  };

  const onDragOver = (e: DragEvent<HTMLDivElement>, card: TtaCard) => {
    if (dragSpriteId === null) return;
    const dragged = sprites.find((s) => s.sprite_id === dragSpriteId);
    if (!dragged || dragged.kind !== card.kind) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    if (dropCardId !== card.id) setDropCardId(card.id);
  };

  const onDrop = (e: DragEvent<HTMLDivElement>, card: TtaCard) => {
    e.preventDefault();
    const raw = e.dataTransfer.getData('text/plain');
    const id = dragSpriteId ?? (raw ? Number(raw) : NaN);
    setDragSpriteId(null);
    setDropCardId(null);
    if (!Number.isFinite(id)) return;
    const dragged = sprites.find((s) => s.sprite_id === id);
    if (!dragged || dragged.kind !== card.kind) return;
    void moveSprite(id, card.id);
  };

  return (
    <div className="csp-wrap">
      <p className="muted">
        Built-in reference templates ({baked.length}) are compiled into the API for all 80 cards. Corrections saved from
        the game-card modal add learned templates ({sprites.length}) that merge into matching automatically — drag a
        learned sprite onto another card to reassign it, or click × to remove a bad crop.
      </p>
      <div className="csp-summary">
        <span className="tag">
          {counts.leaders} / 48 leaders · {counts.wonders} / 32 wonders
        </span>
        <span className="tag">
          {baked.length} built-in · {sprites.length} learned
        </span>
      </div>

      <div className="csp-filters">
        <label className="csp-field">
          <span>Card type</span>
          <select
            className="input-antique"
            value={kindFilter}
            onChange={(e) => setKindFilter(e.target.value as '' | CardKind)}
          >
            <option value="">Leaders &amp; Wonders</option>
            <option value="leader">Leaders only</option>
            <option value="wonder">Wonders only</option>
          </select>
        </label>
        <label className="csp-field">
          <span>Age</span>
          <select
            className="input-antique"
            value={ageFilter}
            onChange={(e) => setAgeFilter(e.target.value as '' | CardAge)}
          >
            <option value="">All ages</option>
            {AGES.map((a) => (
              <option key={a} value={a}>
                Age {a}
              </option>
            ))}
          </select>
        </label>
        <label className="csp-field">
          <span>Source</span>
          <select
            className="input-antique"
            value={sourceFilter}
            onChange={(e) => setSourceFilter(e.target.value as 'all' | 'learned' | 'baked')}
          >
            <option value="all">All (built-in + learned)</option>
            <option value="learned">With learned sprites</option>
            <option value="baked">Built-in only</option>
          </select>
        </label>
        <label className="csp-field">
          <span>Search card</span>
          <input
            type="search"
            className="input-antique"
            placeholder="e.g. Hammurabi, Internet…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
      </div>

      {loading && <p className="muted">Loading sprite library…</p>}
      {error && <LoadNotice message={error} />}
      {notice && <p className="csp-notice" role="status">{notice}</p>}

      {!loading &&
        groups.map((g) => (
          <section key={`${g.age}-${g.kind}`} className="csp-group">
            <h3 className="csp-group-title">
              Age {g.age} {g.kind === 'leader' ? 'Leaders' : 'Wonders'} ({g.cards.length})
            </h3>
            <div className="csp-grid">
              {g.cards.map((card) => {
                const bakedList = sourceFilter === 'learned' ? [] : (bakedByCard.get(card.id) ?? []);
                const learnedList = sourceFilter === 'baked' ? [] : (learnedByCard.get(card.id) ?? []);
                const isDrop = dropCardId === card.id;
                return (
                  // eslint-disable-next-line jsx-a11y-x/no-static-element-interactions
                  <div
                    key={card.id}
                    className={`csp-card${isDrop ? ' drop-over' : ''}`}
                    onDragOver={(e) => onDragOver(e, card)}
                    onDragLeave={() => {
                      if (dropCardId === card.id) setDropCardId(null);
                    }}
                    onDrop={(e) => onDrop(e, card)}
                  >
                    <div className="csp-card-head">
                      <strong>{card.name}</strong>
                      <span className="csp-count">
                        {bakedList.length}
                        {learnedList.length > 0 ? ` + ${learnedList.length}` : ''}
                      </span>
                    </div>
                    <div className="csp-thumbs">
                      {bakedList.map((sp, i) => (
                        <div
                          key={`b-${i}`}
                          className="csp-thumb-wrap baked"
                          title={`Built-in reference #${i + 1} for ${card.name}`}
                        >
                          <img className="csp-thumb" src={sp.thumbnail} alt={`${card.name} built-in`} />
                        </div>
                      ))}
                      {learnedList.map((sp) => (
                        <div
                          key={sp.sprite_id}
                          role="button"
                          tabIndex={0}
                          className={`csp-thumb-wrap learned${dragSpriteId === sp.sprite_id ? ' dragging' : ''}`}
                          draggable
                          onDragStart={(e) => onDragStart(e, sp.sprite_id)}
                          onDragEnd={() => {
                            setDragSpriteId(null);
                            setDropCardId(null);
                          }}
                          title={`Learned sprite #${sp.sprite_id} — drag onto another ${card.kind} to reassign`}
                        >
                          {sp.thumbnail ? (
                            <img className="csp-thumb" src={sp.thumbnail} alt={`${card.name} learned`} />
                          ) : (
                            <span className="csp-thumb-placeholder">#{sp.sprite_id}</span>
                          )}
                          <button
                            type="button"
                            className="csp-del"
                            aria-label={`Delete learned sprite #${sp.sprite_id}`}
                            title="Delete learned sprite"
                            onClick={() => void removeSprite(sp.sprite_id)}
                          >
                            ×
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        ))}
    </div>
  );
}
