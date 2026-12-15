/** The page's one tooltip box: it shows the note of whatever [data-tooltip] element the reader points at, focuses or, for a column's ⓘ, taps. */
import { placeTooltip } from './tooltip-position';

// Long enough to cross the gap between a target and the box without it closing.
const CLOSE_AFTER_MS = 150;

/** startTooltips makes the page's .site-tooltip box show notes: on hover and keyboard focus, and pinned open by a tap or click on a column's ⓘ (.col-note) until another tap, Escape, or focus leaving. The box stays while the pointer is on it. */
export function startTooltips(): void {
  const tooltip = document.querySelector<HTMLElement>('.site-tooltip');
  if (!tooltip) return;
  let target: HTMLElement | null = null;
  let pinned = false;
  let closing: ReturnType<typeof setTimeout> | undefined;

  const place = () => {
    if (!target) return;
    const at = placeTooltip(
      target.getBoundingClientRect(),
      { width: tooltip.offsetWidth, height: tooltip.offsetHeight },
      { width: window.innerWidth, height: window.innerHeight },
      target.classList.contains('tooltip-bottom'),
    );
    tooltip.style.left = `${at.left}px`;
    tooltip.style.top = `${at.top}px`;
  };
  const noted = (e: Event, selector: string) => {
    const el = e.target instanceof Element ? e.target.closest<HTMLElement>(selector) : null;
    return el?.dataset.tooltip?.trim() ? el : null;
  };
  const open = (el: HTMLElement, pin: boolean) => {
    clearTimeout(closing);
    target = el;
    pinned = pin;
    tooltip.textContent = el.dataset.tooltip?.trim() ?? '';
    tooltip.classList.add('visible');
    place();
  };
  const close = () => {
    clearTimeout(closing);
    target = null;
    pinned = false;
    tooltip.classList.remove('visible');
  };
  const inside = (node: EventTarget | null, of: HTMLElement) => node instanceof Node && of.contains(node);

  document.addEventListener(
    'mouseover',
    (e) => {
      if (inside(e.target, tooltip)) return clearTimeout(closing);
      const el = noted(e, '[data-tooltip]');
      if (el && !pinned) open(el, false);
    },
    { passive: true },
  );
  document.addEventListener(
    'mouseout',
    (e) => {
      if (!target || pinned || inside(e.relatedTarget, target)) return;
      clearTimeout(closing);
      closing = setTimeout(close, CLOSE_AFTER_MS);
    },
    { passive: true },
  );
  document.addEventListener('focusin', (e) => {
    const el = noted(e, '[data-tooltip]');
    if (el && !pinned) open(el, false);
  });
  document.addEventListener('focusout', (e) => {
    if (target && inside(e.target, target)) close();
  });
  document.addEventListener('click', (e) => {
    const el = noted(e, '.col-note');
    if (el) return pinned && target === el ? close() : open(el, true);
    if (pinned && !inside(e.target, tooltip)) close();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') close();
  });
  window.addEventListener('scroll', place, { passive: true });
  window.addEventListener('resize', place, { passive: true });
}
