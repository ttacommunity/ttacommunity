/** Prominent centered queue status banner with an animated four-bolt SuperBlitz emblem. */
import { useState } from 'react';
import type { PulseQueueStatus } from '../lib/pulse';
import './PulseQueueBanner.css';

interface Props {
  status: PulseQueueStatus;
}

const BOLT_PATH = 'M11.2 1.5 L3.8 14.2 L9.6 14.2 L7.2 26.5 L16.8 11.4 L10.6 11.4 Z';

export default function PulseQueueBanner({ status }: Props) {
  const [paused, setPaused] = useState(false);

  return (
    <div
      className={`pulse-queue-banner is-${status.state}${paused ? ' is-paused' : ''}`}
      data-queue-state={status.state}
      role="status"
      aria-live="polite"
    >
      {status.active && (
        <button
          type="button"
          className="btn-icon pulse-queue-motion-toggle"
          aria-label={paused ? 'Resume queue animation' : 'Pause queue animation'}
          onClick={() => setPaused((p) => !p)}
        >
          {paused ? '▶' : '⏸'}
        </button>
      )}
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
  );
}
