/** A tournament result: a medal's in a badge of its colour, any other as plain text. */
import type { ReactNode } from 'react';
import type { PlayerResult } from '@ttac/shared/ratings';
import './MedalResult.css';

/** MedalResult draws a result's words, as a badge when it won a medal. */
export default function MedalResult({ medal, children }: { medal: PlayerResult['medal']; children: ReactNode }) {
  return <span className={medal === null ? 'medal-result-plain' : `medal-result medal-result-${medal}`}>{children}</span>;
}
