/** Admin-only drag-and-drop manager for learned leader and wonder icon sprites. */
import { useEffect, useMemo, useState, type DragEvent } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import {
  deleteCardSprite,
  listCardSprites,
  updateCardSprite,
  type CardSpriteItem,
} from '@ttac/shared/ratings';
import { fetchMe } from '../lib/account';
import { AGES, TTA_CARDS, type CardAge, type CardKind, type TtaCard } from '../lib/tta-cards';
import Panel from './Panel';
import './CardSpritesPage.css';

export default function CardSpritesPage({ apiUrl }: { apiUrl: string }) {
  const [isAdmin, setIsAdmin] = useState<boolean | null>(null);
  const [sprites, setSprites] = useState<CardSpriteItem[]>([]);
  const [counts, setCounts] = useState<{ leaders: number; wonders: number }>({ leaders: 0, wonders: 0 });
  const [kindFilter, setKindFilter] = useState<'' | CardKind>('');
  const [ageFilter, setAgeFilter] = useState<'' | CardAge>('');
  const [statusFilter, setStatusFilter] = useState<'all' | 'learned' | 'missing'>('all');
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
    fetchMe(apiUrl)
      .then((me) => {
        if (cancelled) return;
        const admin = me?.admin_role === 'admin';
        setIsAdmin(admin);
        if (!admin) {
          setLoading(false);
          return;
        }
        return listCardSprites(apiUrl).then((res) => {
          if (cancelled) return;
          setSprites(res.sprites);
          setCounts({ leaders: res.learned_leaders, wonders: res.learned_wonders });
          setLoading(false);
        });
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : 'Failed to load learned sprites');
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [apiUrl]);

  const spritesByCard = useMemo(() => {
    const map = new Map<string, CardSpriteItem[]>();
    for (const sp of sprites) {
      const list = map.get(sp.card_id);
      if (list) list.push(sp);
      else map.set(sp.card_id, [sp]);
    }
    return map;
  }, [sprites]);

  const filteredByAge = useMemo(() => {
    const q = search.trim().toLowerCase();
    const groups: { age: CardAge; kind: CardKind; cards: TtaCard[] }[] = [];
    const kinds: CardKind[] = kindFilter ? [kindFilter] : ['leader', 'wonder'];
    const ages: CardAge[] = ageFilter ? [ageFilter] : [...AGES];
    for (const age of ages) {
      for (const kind of kinds) {
        const cards = TTA_CARDS.filter((c) => {
          if (c.age !== age || c.kind !== kind) return false;
          if (q && !c.name.toLowerCase().includes(q) && !c.id.includes(q)) return false;
          const has = (spritesByCard.get(c.id)?.length ?? 0) > 0;
          if (statusFilter === 'learned' && !has) return false;
          if (statusFilter === 'missing' && has) return false;
          return true;
        }).sort((a, b) => a.name.localeCompare(b.name));
        if (cards.length > 0) groups.push({ age, kind, cards });
      }
    }
    return groups;
  }, [kindFilter, ageFilter, statusFilter, search, spritesByCard]);

  const moveSprite = async (spriteId: number, targetCardId: string) => {
    const current = sprites.find((s) => s.sprite_id === spriteId);
    if (!current || current.card_id === targetCardId) return;
    const prev = sprites;
    setError(null);
    setNotice(null);
    setSprites((list) => list.map((s) => (s.sprite_id === spriteId ? { ...s, card_id: targetCardId } : s)));
    try {
      const res = await updateCardSprite(apiUrl, spriteId, targetCardId);
      setSprites((list) => list.map((s) => (s.sprite_id === spriteId ? res.sprite : s)));
      setCounts({ leaders: res.learned_leaders, wonders: res.learned_wonders });
      const targetName = TTA_CARDS.find((c) => c.id === targetCardId)?.name ?? targetCardId;
      setNotice(`Moved sprite #${spriteId} to ${targetName}.`);
    } catch (e: unknown) {
      setSprites(prev);
      setError(e instanceof Error ? e.message : 'Failed to reassign sprite');
    }
  };

  const removeSprite = async (spriteId: number) => {
    const prev = sprites;
    setError(null);
    setNotice(null);
    setSprites((list) => list.filter((s) => s.sprite_id !== spriteId));
    try {
      const res = await deleteCardSprite(apiUrl, spriteId);
      setCounts({ leaders: res.learned_leaders, wonders: res.learned_wonders });
      setNotice(`Deleted sprite #${spriteId}.`);
    } catch (e: unknown) {
      setSprites(prev);
      setError(e instanceof Error ? e.message : 'Failed to delete sprite');
    }
  };

  const onDragStart = (e: DragEvent<HTMLDivElement>, spriteId: number) => {
    setDragSpriteId(spriteId);
    e.dataTransfer.setData('text/plain', String(spriteId));
    e.dataTransfer.effectAllowed = 'move';
  };

  const onDragEnd = () => {
    setDragSpriteId(null);
    setDropCardId(null);
  };

  const onDragOver = (e: DragEvent<HTMLElement>, cardId: string) => {
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    if (dropCardId !== cardId) setDropCardId(cardId);
  };

  const onDrop = (e: DragEvent<HTMLElement>, cardId: string) => {
    e.preventDefault();
    const raw = e.dataTransfer.getData('text/plain');
    const id = dragSpriteId ?? Number(raw);
    setDragSpriteId(null);
    setDropCardId(null);
    if (Number.isFinite(id) && id > 0) {
      void moveSprite(id, cardId);
    }
  };

  return (
    <div className="spg-wrap">
      <PageHeader
        title="Learned Card Sprites"
        icon="🖼️"
        subtitle="Drag any learned icon thumbnail onto another card to reassign it, or click × to remove a bad crop."
      />

      {isAdmin === false && (
        <Panel id="sprites-denied" title="Admin access required">
          <p className="spg-muted">
            Sign in with an admin account to view and edit learned card sprites.{' '}
            <a href="/ratings/cards/">Back to Leaders &amp; Wonders</a>
          </p>
        </Panel>
      )}

      {isAdmin && (
        <>
          <Panel
            id="sprites-filters"
            title="Sprite Library"
            aside={
              <>
                <span className="tag">
                  Leaders: {counts.leaders}/48 · Wonders: {counts.wonders}/32
                </span>
                <a href="/ratings/cards/" className="btn-antique btn-compact">
                  ← Stats
                </a>
              </>
            }
          >
            <div className="spg-filters">
              <label className="spg-field">
                <span>Search</span>
                <input
                  type="search"
                  className="input-antique"
                  placeholder="Filter by card name…"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </label>
              <label className="spg-field">
                <span>Card Type</span>
                <select className="input-antique" value={kindFilter} onChange={(e) => setKindFilter(e.target.value as typeof kindFilter)}>
                  <option value="">Leaders &amp; Wonders</option>
                  <option value="leader">Leaders only</option>
                  <option value="wonder">Wonders only</option>
                </select>
              </label>
              <label className="spg-field">
                <span>Age</span>
                <select className="input-antique" value={ageFilter} onChange={(e) => setAgeFilter(e.target.value as typeof ageFilter)}>
                  <option value="">All ages</option>
                  {AGES.map((a) => (
                    <option key={a} value={a}>
                      Age {a}
                    </option>
                  ))}
                </select>
              </label>
              <label className="spg-field">
                <span>Status</span>
                <select className="input-antique" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value as typeof statusFilter)}>
                  <option value="all">All 80 cards</option>
                  <option value="learned">Learned only</option>
                  <option value="missing">Missing only</option>
                </select>
              </label>
            </div>
            {error && <p className="spg-error" role="alert">{error}</p>}
            {notice && <p className="spg-notice" role="status">{notice}</p>}
          </Panel>

          {loading && <p className="spg-muted">Loading learned sprites…</p>}

          {!loading &&
            filteredByAge.map((group) => (
              <Panel
                key={`${group.age}-${group.kind}`}
                id={`sprites-${group.age}-${group.kind}`}
                title={`Age ${group.age} ${group.kind === 'leader' ? 'Leaders' : 'Wonders'}`}
              >
                <div className="spg-grid">
                  {group.cards.map((card) => {
                    const list = spritesByCard.get(card.id) ?? [];
                    const isOver = dropCardId === card.id;
                    return (
                      <article
                        key={card.id}
                        className={`spg-card${isOver ? ' drop-over' : ''}${list.length === 0 ? ' missing' : ''}`}
                        onDragOver={(e) => onDragOver(e, card.id)}
                        onDragLeave={() => {
                          if (dropCardId === card.id) setDropCardId(null);
                        }}
                        onDrop={(e) => onDrop(e, card.id)}
                      >
                        <header className="spg-card-head">
                          <strong>{card.name}</strong>
                          <span className="spg-count">{list.length}</span>
                        </header>
                        {list.length === 0 ? (
                          <div className="spg-empty">Missing — drop icon here</div>
                        ) : (
                          <div className="spg-thumbs">
                            {list.map((sp) => (
                              <div
                                key={sp.sprite_id}
                                className={`spg-thumb-wrap${dragSpriteId === sp.sprite_id ? ' dragging' : ''}`}
                                draggable
                                onDragStart={(e) => onDragStart(e, sp.sprite_id)}
                                onDragEnd={onDragEnd}
                                title={`Sprite #${sp.sprite_id} — drag onto another card to reassign`}
                              >
                                {sp.thumbnail ? (
                                  <img
                                    src={sp.thumbnail}
                                    alt={`${card.name} sprite #${sp.sprite_id}`}
                                    className="spg-thumb"
                                    width={44}
                                    height={44}
                                    draggable={false}
                                  />
                                ) : (
                                  <span className="spg-thumb-placeholder">#{sp.sprite_id}</span>
                                )}
                                <button
                                  type="button"
                                  className="spg-del"
                                  aria-label={`Delete sprite #${sp.sprite_id} from ${card.name}`}
                                  title="Delete this sprite"
                                  onClick={() => void removeSprite(sp.sprite_id)}
                                >
                                  ×
                                </button>
                              </div>
                            ))}
                          </div>
                        )}
                      </article>
                    );
                  })}
                </div>
              </Panel>
            ))}
        </>
      )}
    </div>
  );
}
