/** Zoomable holds something drawn wider than the page, such as a bracket: fitted to the width until zoomed by its buttons or two fingers. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode, type RefObject } from 'react';
import { anchoredScroll, fitZoom, pinchZoom, stepZoom } from '../lib/bracket';
import './Zoomable.css';

interface Props {
  /** What the buttons zoom, for a screen reader. */
  label: string;
  /** The smallest size it is shown at, as a share of full size; wider than that, it scrolls. */
  least: number;
  /** The zoomed element, for a page that measures what is drawn in it. */
  content: RefObject<HTMLDivElement | null>;
  /** Names what is drawn: a change fits it to the width again. */
  drawn: string;
  children: ReactNode;
}

export default function Zoomable({ label, least, content, drawn, children }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [chosen, setChosen] = useState<number | null>(null);
  const [fit, setFit] = useState(1);
  const zoom = chosen ?? fit;
  useEffect(() => {
    const b = box.current;
    const t = content.current;
    if (b === null || t === null) return;
    const measure = () => {
      const was = t.style.zoom;
      t.style.zoom = '1';
      const css = getComputedStyle(b);
      setFit(fitZoom(b.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight), t.scrollWidth, least));
      t.style.zoom = was;
    };
    const watch = new ResizeObserver(measure);
    watch.observe(b);
    return () => watch.disconnect();
  }, [content, drawn, least]);
  // A change of size keeps a point still: between the fingers, or the middle of what is in view.
  const anchor = useRef<{ dx: number; dy: number; from: number; sx: number; sy: number } | null>(null);
  const zoomTo = (next: number | null, x?: number, y?: number) => {
    const b = box.current;
    const t = content.current;
    if (b !== null && t !== null) {
      const r = t.getBoundingClientRect();
      const bx = b.getBoundingClientRect();
      const ax = x ?? bx.left + b.clientWidth / 2;
      const ay = y ?? (Math.max(r.top, 0) + Math.min(r.bottom, window.innerHeight)) / 2;
      anchor.current = { dx: ax - r.left, dy: ay - r.top, from: zoom, sx: b.scrollLeft, sy: window.scrollY };
    }
    setChosen(next);
  };
  useLayoutEffect(() => {
    if (content.current !== null) {
      content.current.style.zoom = String(zoom);
      content.current.style.setProperty('--zoom', String(zoom));
    }
    const a = anchor.current;
    anchor.current = null;
    if (a === null || box.current === null) return;
    box.current.scrollLeft = anchoredScroll(a.sx, a.dx, a.from, zoom);
    window.scrollTo(window.scrollX, anchoredScroll(a.sy, a.dy, a.from, zoom));
  }, [content, zoom]);
  // Two fingers zoom it; touch-action in the CSS leaves one finger to scroll.
  const touches = useRef(new Map<number, { x: number; y: number }>());
  const pinch = useRef<{ from: number; apart: number } | null>(null);
  const apart = () => {
    const [a, b] = [...touches.current.values()];
    return a === undefined || b === undefined ? 0 : Math.hypot(a.x - b.x, a.y - b.y);
  };
  const touchDown = (e: PointerEvent) => {
    if (e.pointerType !== 'touch') return;
    touches.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (touches.current.size === 2) pinch.current = { from: zoom, apart: apart() };
  };
  const touchMove = (e: PointerEvent) => {
    if (!touches.current.has(e.pointerId)) return;
    touches.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const [a, b] = [...touches.current.values()];
    if (pinch.current !== null && a !== undefined && b !== undefined) {
      zoomTo(pinchZoom(pinch.current.from, pinch.current.apart, apart(), least), (a.x + b.x) / 2, (a.y + b.y) / 2);
    }
  };
  const touchUp = (e: PointerEvent) => {
    touches.current.delete(e.pointerId);
    if (touches.current.size < 2) pinch.current = null;
  };
  return (
    <div className="zoomable" ref={box} onPointerDown={touchDown} onPointerMove={touchMove} onPointerUp={touchUp} onPointerCancel={touchUp}>
      <div className="zoomable-controls" role="group" aria-label={label}>
        <button type="button" className="btn-icon" aria-label={tr('Zoom out')} onClick={() => zoomTo(stepZoom(zoom, -1, least))}>
          −
        </button>
        <button type="button" className="btn-quiet" aria-pressed={chosen === null} onClick={() => zoomTo(null)}>
          {tr('Fit to screen')}
        </button>
        <button type="button" className="btn-icon" aria-label={tr('Zoom in')} onClick={() => zoomTo(stepZoom(zoom, 1, least))}>
          +
        </button>
        <span className="zoomable-size">{Math.round(zoom * 100)}%</span>
      </div>
      <div className="zoomable-content" ref={content}>
        {children}
      </div>
    </div>
  );
}
