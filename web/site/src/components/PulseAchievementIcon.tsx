/** Crisp inline SVG iconography for every TTA Pulse achievement badge (colour inherited via role tokens). */
import type { PulseAchievement } from '../lib/pulse-achievements';

export default function PulseAchievementIcon({ achievement }: { achievement: PulseAchievement }) {
  const { code, rank, tier } = achievement;
  const label = code === 'season_top10' && rank ? `#${rank}` : tier ? String(tier) : '';

  return (
    <svg className="pulse-ach-svg" viewBox="0 0 32 32" fill="none" aria-hidden="true" focusable="false">
      {(code === 'season_gold' || code === 'season_silver' || code === 'season_bronze') && (
        <>
          <path d="M10 4h12v7a6 6 0 0 1-12 0V4Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" />
          <path d="M10 6H6v3a4 4 0 0 0 4 4M22 6h4v3a4 4 0 0 1-4 4" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
          <path d="M16 17v5M11 26h10M13 22h6v4h-6z" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
          <text x="16" y="13.2" textAnchor="middle" fill="currentColor" fontSize="8" fontWeight="800">
            {code === 'season_gold' ? '1' : code === 'season_silver' ? '2' : '3'}
          </text>
        </>
      )}
      {code === 'season_top10' && (
        <>
          <path d="M16 3 27 8v8c0 6.2-4.6 10.6-11 13C9.6 26.6 5 22.2 5 16V8l11-5Z" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeWidth="1.8" />
          <text x="16" y="19.5" textAnchor="middle" fill="currentColor" fontSize="8.5" fontWeight="800">
            {label || '#10'}
          </text>
        </>
      )}
      {code === 'culture_king' && (
        <>
          <path d="M4 23 7 9l5.5 5L16 6l3.5 8L25 9l3 14H4Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
          <path d="M6 27h20" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        </>
      )}
      {code === 'invincible' && (
        <>
          <path d="M16 3 26 7v8c0 6.5-4.3 11.1-10 14C10.3 26.1 6 21.5 6 15V7l10-4Z" fill="currentColor" fillOpacity="0.2" stroke="currentColor" strokeWidth="1.8" />
          <path d="m11.5 16 3 3 6-6.5" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}
      {code === 'most_games' && (
        <>
          <rect x="4" y="6" width="15" height="15" rx="2.5" fill="currentColor" fillOpacity="0.18" stroke="currentColor" strokeWidth="1.7" />
          <rect x="13" y="11" width="15" height="15" rx="2.5" fill="currentColor" fillOpacity="0.24" stroke="currentColor" strokeWidth="1.7" />
          <circle cx="18" cy="16" r="1.4" fill="currentColor" />
          <circle cx="23" cy="21" r="1.4" fill="currentColor" />
        </>
      )}
      {code === 'biggest_winstreak' && (
        <>
          <path d="M17 3c1.5 5.5 7 7.2 7 13.5a8 8 0 0 1-16 0c0-3.3 1.7-6.1 4-8-.2 2.4 1 4 2.5 4.2-.8-3.8 0-7.2 2.5-9.7Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
          <path d="M16 24.5a3.5 3.5 0 0 0 3.5-3.5c0-2-1.5-3.2-2.8-4.5-1.2 1.3-4.2 2.8-4.2 4.5a3.5 3.5 0 0 0 3.5 3.5Z" fill="currentColor" fillOpacity="0.5" />
        </>
      )}
      {code === 'most_consecutive_days' && (
        <>
          <rect x="4" y="7" width="24" height="20" rx="3" fill="currentColor" fillOpacity="0.16" stroke="currentColor" strokeWidth="1.8" />
          <path d="M4 13h24M10 4v5M22 4v5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
          <path d="m10 19 3 3 9-7" stroke="currentColor" strokeWidth="2.1" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}
      {code === 'best_newcomer' && (
        <>
          <path d="M16 4 19 12.2l8.5.5-6.6 5.4 2.2 8.4L16 21.8 8.9 26.5l2.2-8.4L4.5 12.7l8.5-.5L16 4Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" />
        </>
      )}
      {code === 'most_improved' && (
        <>
          <path d="M5 24h22" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
          <path d="m6 20 7-7 5 4 8-9" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
          <path d="M21 8h5v5" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}
      {code === 'giant_slayer' && (
        <>
          <path d="m25 5-14 14M20 5h5v5M7 22l4 4M9 20l-4 4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
          <circle cx="11" cy="11" r="3" fill="currentColor" fillOpacity="0.28" stroke="currentColor" strokeWidth="1.5" />
        </>
      )}
      {code === 'highest_win_rate' && (
        <>
          <circle cx="16" cy="16" r="11" fill="currentColor" fillOpacity="0.16" stroke="currentColor" strokeWidth="1.8" />
          <path d="m11 21 10-10" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
          <circle cx="11.5" cy="11.5" r="2.2" fill="currentColor" />
          <circle cx="20.5" cy="20.5" r="2.2" fill="currentColor" />
        </>
      )}
      {code === 'best_random_partner' && (
        <>
          <circle cx="11" cy="11" r="4" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.7" />
          <circle cx="21" cy="11" r="4" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.7" />
          <path d="M4.5 25c0-4 2.9-6.5 6.5-6.5 1.8 0 3.4.6 4.6 1.7M27.5 25c0-4-2.9-6.5-6.5-6.5-2.6 0-4.9 1.4-6 3.5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
        </>
      )}
      {code === 'most_unique_opponents' && (
        <>
          <circle cx="16" cy="16" r="11" fill="currentColor" fillOpacity="0.15" stroke="currentColor" strokeWidth="1.8" />
          <ellipse cx="16" cy="16" rx="5" ry="11" stroke="currentColor" strokeWidth="1.5" />
          <path d="M5.5 13h21M5.5 19h21" stroke="currentColor" strokeWidth="1.5" />
        </>
      )}
      {code === 'marathoner' && (
        <>
          <path d="M18 3 8 18h7l-1 11 10-15h-7l1-11Z" fill="currentColor" fillOpacity="0.24" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
        </>
      )}
      {code === 'all_rounder' && (
        <>
          <circle cx="16" cy="16" r="11" stroke="currentColor" strokeWidth="1.8" fill="currentColor" fillOpacity="0.14" />
          <path d="m16 7 2.8 6.2L25 16l-6.2 2.8L16 25l-2.8-6.2L7 16l6.2-2.8L16 7Z" fill="currentColor" fillOpacity="0.35" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" />
        </>
      )}
      {code === 'ironman' && (
        <>
          <path d="M8 6h16v4l-5 6 5 6v4H8v-4l5-6-5-6V6Z" fill="currentColor" fillOpacity="0.2" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
          <path d="M11 23h10" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        </>
      )}
      {code === 'bulwark' && (
        <>
          <path d="M16 3 26 7v9c0 5.5-4 9.7-10 12.5C10 25.7 6 21.5 6 16V7l10-4Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" />
          <path d="M16 8v15M10.5 14.5h11" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
        </>
      )}
      {code === 'founding_season' && (
        <>
          <path d="M6 12h20M8 12v11M13 12v11M19 12v11M24 12v11M5 26h22M16 5 5 11h22L16 5Z" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" fill="currentColor" fillOpacity="0.16" />
        </>
      )}
      {code === 'full_shield' && (
        <>
          <path d="M16 3 26 7v8.5c0 5.8-4.2 10.3-10 13-5.8-2.7-10-7.2-10-13V7l10-4Z" fill="currentColor" fillOpacity="0.28" stroke="currentColor" strokeWidth="1.9" />
          <text x="16" y="19.5" textAnchor="middle" fill="currentColor" fontSize="9.5" fontWeight="800">
            10
          </text>
        </>
      )}
      {code === 'season_veteran' && (
        <>
          <path d="M16 4 25 9v10l-9 9-9-9V9l9-5Z" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
          <text x="16" y="19.5" textAnchor="middle" fill="currentColor" fontSize="9.5" fontWeight="800">
            {label}
          </text>
        </>
      )}
      {code === 'games_milestone' && (
        <>
          <circle cx="16" cy="16" r="11.5" fill="currentColor" fillOpacity="0.22" stroke="currentColor" strokeWidth="1.8" />
          <circle cx="16" cy="16" r="8.5" stroke="currentColor" strokeWidth="1.2" strokeOpacity="0.6" />
          <text x="16" y="19.2" textAnchor="middle" fill="currentColor" fontSize={label.length >= 3 ? '7.5' : '9'} fontWeight="800">
            {label}
          </text>
        </>
      )}
    </svg>
  );
}
