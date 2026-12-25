/** Compact queue status card with an animated four-bolt SuperBlitz emblem and expandable slot counts. */
import { tr } from '@ttac/shared/i18n';
import { useId, useState } from 'react';
import type { PulseQueueStatus, PulseSlotSummary } from '../lib/pulse';
import './PulseQueueBanner.css';

interface Props {
  status: PulseQueueStatus;
  slot?: PulseSlotSummary;
}

const BOLT_PATH = 'M11.2 1.5 L3.8 14.2 L9.6 14.2 L7.2 26.5 L16.8 11.4 L10.6 11.4 Z';

const MODE_BREAKDOWN: ReadonlyArray<{ key: keyof PulseSlotSummary['mode_counts']; label: string; tip: string }> = [
  { key: '1v1', label: '1v1', tip: tr('1v1 Duel queued players') },
  { key: '3p', label: '3p', tip: tr('3-player FFA queued players') },
  { key: '4p', label: '4p', tip: tr('4-player FFA queued players') },
  { key: '2v2_fixed', label: tr('2v2 Fix'), tip: tr('2v2 Fixed Partner queued players') },
  { key: '2v2_random', label: tr('2v2 Rnd'), tip: tr('2v2 Random Partner queued players') },
];

export default function PulseQueueBanner({ status, slot }: Props) {
  const [paused, setPaused] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();

  return (
    <div
      className={`pulse-queue-banner is-${status.state}${paused ? ' is-paused' : ''}${expanded ? ' is-expanded' : ''}`}
      data-queue-state={status.state}
    >
      {status.active && (
        <button
          type="button"
          className="btn-icon pulse-queue-motion-toggle"
          aria-label={paused ? tr('Resume queue animation') : tr('Pause queue animation')}
          title={paused ? tr('Resume animation') : tr('Pause animation')}
          onClick={() => setPaused((p) => !p)}
        >
          {paused ? '▶' : '⏸'}
        </button>
      )}

      <div className="pulse-queue-main" role="status" aria-live="polite">
        <div className="pulse-queue-emblem" aria-hidden="true">
          <span className="pulse-queue-ring pulse-queue-ring-outer" />
          <span className="pulse-queue-ring pulse-queue-ring-inner" />
          <svg className="pulse-superblitz-icon" viewBox="0 0 64 40" focusable="false">
            <g transform="translate(4 9) scale(0.95)">
              <path className="pulse-bolt pulse-bolt-1" d={BOLT_PATH} />
            </g>
            <g transform="translate(15 2) scale(1.0)">
              <path className="pulse-bolt pulse-bolt-2" d={BOLT_PATH} />
            </g>
            <g transform="translate(27 9) scale(0.95)">
              <path className="pulse-bolt pulse-bolt-3" d={BOLT_PATH} />
            </g>
            <g transform="translate(38 2) scale(1.0)">
              <path className="pulse-bolt pulse-bolt-4" d={BOLT_PATH} />
            </g>
            <g className="pulse-sparks">
              <line className="pulse-spark pulse-spark-1" x1="11" y1="12" x2="5" y2="7" />
              <line className="pulse-spark pulse-spark-2" x1="25" y1="4" x2="23" y2="-3" />
              <line className="pulse-spark pulse-spark-3" x1="49" y1="3" x2="53" y2="-3" />
              <line className="pulse-spark pulse-spark-4" x1="56" y1="15" x2="62" y2="12" />
              <line className="pulse-spark pulse-spark-5" x1="12" y1="33" x2="6" y2="38" />
              <line className="pulse-spark pulse-spark-6" x1="36" y1="33" x2="40" y2="39" />
            </g>
          </svg>
        </div>
        <div className="pulse-queue-banner-copy">
          <p className="pulse-queue-banner-title">{status.title}</p>
          <p className="pulse-queue-banner-detail">{status.detail}</p>
        </div>
      </div>

      {slot !== undefined && (
        <div className="pulse-queue-counts">
          <button
            type="button"
            className="pulse-counts-toggle"
            aria-expanded={expanded}
            aria-controls={detailsId}
            title={expanded ? tr('Hide mode breakdown') : tr('Click to show queue breakdown by mode')}
            onClick={() => setExpanded((e) => !e)}
          >
            <span className="pulse-count-stat" title={tr('{count} queued for this slot', { count: slot.queued_total })}>
              <span aria-hidden="true">👥</span>
              <span className="pulse-count-value">{slot.queued_total}</span>
              <span className="visually-hidden"> {tr('queued')}</span>
            </span>
            <span className="pulse-count-stat pulse-count-ready" title={tr('{count} confirmed ready', { count: slot.ready_total })}>
              <span aria-hidden="true">✓</span>
              <span className="pulse-count-value">{slot.ready_total}</span>
              <span className="visually-hidden"> {tr('ready')}</span>
            </span>
            <span className="pulse-counts-chevron" aria-hidden="true">
              {expanded ? '◂' : '▸'}
            </span>
          </button>

          {expanded && (
            <div id={detailsId} className="pulse-counts-breakdown" aria-label={tr('Queued players by mode')}>
              {MODE_BREAKDOWN.map((m) => (
                <span key={m.key} className="pulse-mode-chip" title={m.tip}>
                  <span className="pulse-mode-chip-label">{m.label}</span>
                  <span className="pulse-mode-chip-value">{slot.mode_counts[m.key]}</span>
                </span>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
