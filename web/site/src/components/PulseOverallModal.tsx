/** Inline link button on the Pulse guide that opens a modal showing the Overall rating formula and worked examples. */
import { useRef, useState } from 'react';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import { tr } from '@ttac/shared/i18n';

export default function PulseOverallModal() {
  const [open, setOpen] = useState(false);
  const dialog = useRef<HTMLDialogElement | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);

  return (
    <>
      <button ref={opener} type="button" className="btn-text" onClick={() => setOpen(true)}>
        {tr('See the formula and worked examples')}
      </button>
      {open && opener.current !== null && (
        <Sheet
          dialog={dialog}
          id="pulse-overall-math"
          title={tr('How Overall Rating Is Calculated')}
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
            <SheetSection title={tr('The formula')}>
              <p>
                {tr('Each free-for-all format (1v1, 3p, 4p) runs in its own independent Glicko-2 stream. For each format you have played, let C be its activity-free conservative score (r − 3·RD), sorted from strongest C(1) to weakest C(3):')}
              </p>
              <div className="formula">
                Overall = C(1) + 0.07 × m(2) × (C(2) − 900) + 0.07 × m(3) × (C(3) − 900) − Inactivity
              </div>
              <p>
                {tr('Here m(k) = min(1, progress / target) ramps smoothly from 0 to 1 as you complete calibration in that format (5* credits in 1v1, 4 games in 3p, 3 games in 4p). Modes you have not played contribute 0. One shared inactivity penalty is subtracted at the end based on your latest game in any free-for-all format.')}
              </p>
            </SheetSection>

            <SheetSection title={tr('Example profiles (calibrated)')}>
              <table className="leaderboard-table">
                <thead>
                  <tr>
                    <th className="col-start">{tr('Profile (1v1 / 3p / 4p)')}</th>
                    <th className="num">{tr('Adjustment')}</th>
                    <th className="num">{tr('Overall')}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td className="col-start">{tr('1300 / — / — (1v1 specialist)')}</td>
                    <td className="num">0.0</td>
                    <td className="num"><strong>1300.0</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('1300 / 900 / 460 (4p after 1 loss, 1/3 ramp)')}</td>
                    <td className="num">−10.3</td>
                    <td className="num"><strong>1289.7</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('1300 / 1100 / 1050 (solid all-rounder)')}</td>
                    <td className="num">+24.5</td>
                    <td className="num"><strong>1324.5</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('1300 / 1300 / 1300 (strong in all 3)')}</td>
                    <td className="num">+56.0</td>
                    <td className="num"><strong>1356.0</strong></td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('1600 / 1600 / 1600 (late-season elite)')}</td>
                    <td className="num">+98.0</td>
                    <td className="num"><strong>1698.0</strong></td>
                  </tr>
                </tbody>
              </table>
            </SheetSection>

            <SheetSection title={tr('When does Overall decrease? (Simulated 3p results)')}>
              <p>
                {tr('Against a calibrated ~1500 pool, your strongest format is never touched — only the gentle 3p adjustment moves:')}
              </p>
              <table className="leaderboard-table">
                <thead>
                  <tr>
                    <th className="col-start">{tr('3p results (1st–2nd–3rd)')}</th>
                    <th className="num">{tr('Ramp')}</th>
                    <th className="num">{tr('3p Cons.')}</th>
                    <th className="num">{tr('Overall change')}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td className="col-start">{tr('0–0–1 (1 game, last)')}</td>
                    <td className="num">1/4</td>
                    <td className="num">612.8</td>
                    <td className="num">−5.0</td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('0–0–4 (4 straight lasts)')}</td>
                    <td className="num">4/4</td>
                    <td className="num">482.4</td>
                    <td className="num">−29.2</td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('0–1–3 (below average)')}</td>
                    <td className="num">4/4</td>
                    <td className="num">733.0</td>
                    <td className="num">−11.7</td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('0–2–2 (0 wins, 50% non-last)')}</td>
                    <td className="num">4/4</td>
                    <td className="num">892.6</td>
                    <td className="num">−0.5</td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('1–2–1 (average ~1500)')}</td>
                    <td className="num">4/4</td>
                    <td className="num">1091.5</td>
                    <td className="num">+13.4</td>
                  </tr>
                  <tr>
                    <td className="col-start">{tr('4–0–0 (dominant 3p)')}</td>
                    <td className="num">4/4</td>
                    <td className="num">1310.3</td>
                    <td className="num">+28.7</td>
                  </tr>
                </tbody>
              </table>
              <p>
                {tr('Finishing out of last place roughly half the time (0–2–2) is close to break-even; even a single unlucky 3p loss only trims about 5 points instead of dragging down your 1v1 rating.')}
              </p>
            </SheetSection>
          </div>
        </Sheet>
      )}
    </>
  );
}
