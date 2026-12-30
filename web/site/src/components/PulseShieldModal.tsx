/** Inline link button on the Pulse guide that opens a modal explaining Upset Shield motivation, rules, and worked examples. */
import { useRef, useState } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import { tr } from '@ttac/shared/i18n';

export default function PulseShieldModal() {
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);

  return (
    <>
      <button ref={opener} type="button" className="btn-text" onClick={() => setOpen(true)}>
        {tr('How Upset Shield works')}
      </button>
      {open && opener.current !== null && (
        <Sheet
          dialog={dialog}
          id="pulse-upset-shield-math"
          title={tr('How Upset Shield Works')}
          opener={opener.current}
          holds="table"
          onClose={() => setOpen(false)}
          actions={
            <button type="button" className="btn-antique" onClick={() => dialog.current?.close()}>
              {tr('Close')}
            </button>
          }
        >
          <div className="sheet-body">
            <SheetSection title={tr('Why Upset Shield exists')}>
              <p>
                {tr('When the queue pairs a top contender with someone 400–600 points lower, pure Glicko-2 expects a 90–97% win rate. Winning gains only about +1 to +3 points, while a single bad card draw or blitz slip loses 30+ points and spikes rating volatility — it can feel like “nothing to win, everything to lose.”')}
              </p>
              <p>
                {tr('The old Pulse tried to fix this with a minimum rating-gain floor on wins against much weaker opponents. We do not do that here: guaranteeing extra points on lopsided wins creates net positive expected value against weak opponents, skewing the ladder toward facing weaker players instead of top rivals.')}
              </p>
            </SheetSection>

            <SheetSection title={tr('What we do instead')}>
              <p>
                {tr('Each mode track (1v1, 3p, 4p, 2v2, and Fixed Pairs) keeps a bounded Upset Shield meter of 0–10 charges, reset each season. You still receive your normal Glicko-2 rating gain when winning as a heavy favorite; shield charges themselves carry no extra bonus points on top of your rating, so they can never be farmed to climb past rivals. Only calibrated players earn or spend charges, and underdogs always receive their full, unshielded Glicko-2 gain.')}
              </p>
              <div className="formula">
                Heavy favorite (E ≥ 90%): win → +1🛡 (max 10) · upset loss → spend k = min(Shield, 5), loss weight × (1 − 0.10·k)
              </div>
              <p>
                {tr('E ≥ 90% corresponds to roughly 385–400+ rating points ahead in 1v1 against a calibrated opponent (or ~275+ team-average points in 2v2 because of √2 team scaling). Scaling the upset’s Glicko-2 weight softens both the rating drop and the volatility/RD spike. Draws are neutral. In 3p/4p, you earn at most +1 charge per match if you beat a heavy underdog without losing to one, and charges only shield pairwise losses against heavy underdogs. Against uncalibrated opponents, E uses their converged calibration prior (leave-one-out after the season seals).')}
              </p>
              <p>
                {tr('You can view a player’s current shield meter in the standings table by turning on “Show raw rating & shield”, on each calibrated mode card of their Pulse player profile, and as +1🛡 / −k🛡 badges beside affected games in match history.')}
              </p>
            </SheetSection>

            <SheetSection title={tr('Worked example: 4–1 vs 450 pts lower')}>
              <p>
                {tr('A calibrated 1950 player (RD 75) plays five 1500 opponents (RD 75, E ≈ 93% each) and goes W, W, W, L, W. Conservative leaderboard deltas (r − 3·RD) and raw deltas (r):')}
              </p>
              <table className="leaderboard-table">
                <thead>
                  <tr>
                    <th className="col-start">{tr('Scenario')}</th>
                    <th className="num">{tr('Game 1–3 (W)')}</th>
                    <th className="num">{tr('Game 4 (L)')}</th>
                    <th className="num">{tr('Game 5 (W)')}</th>
                    <th className="num">{tr('Net (Cons. / r)')}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td className="col-start">{tr('Without Shield')}</td>
                    <td className="num">+1.6, +1.6, +1.6</td>
                    <td className="num">−30.8</td>
                    <td className="num">+2.2</td>
                    <td className="num"><strong>−23.8 / −20.3</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('Shield (starts 0/10 → 3 spent)')}</td>
                    <td className="num">+1.6, +1.6, +1.6 (+3🛡)</td>
                    <td className="num">−22.3 (−3🛡)</td>
                    <td className="num">+2.0 (+1🛡)</td>
                    <td className="num"><strong>−15.5 / −11.5</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('Shield (starts 5/10 → 5 spent)')}</td>
                    <td className="num">+1.6, +1.6, +1.6 (+3🛡)</td>
                    <td className="num">−16.6 (−5🛡)</td>
                    <td className="num">+1.9 (+1🛡)</td>
                    <td className="num"><strong>−9.9 / −5.6</strong></td>
                  </tr>
                </tbody>
              </table>
              <p>
                {tr('Going 4–1 (80%) against ~93%-expected opponents is still net negative in every case — so weak matchups never print rating — while the shield softens a single unlucky loss by up to 50%.')}
              </p>
            </SheetSection>
          </div>
        </Sheet>
      )}
    </>
  );
}
