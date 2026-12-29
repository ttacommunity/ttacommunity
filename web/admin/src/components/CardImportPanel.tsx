/** Admin panel to import parsed leader and wonder stats (ttacommunity_cards.json) with a dry-run preview. */
import { useState, type ChangeEvent } from 'react';
import * as req from '../lib/admin-requests';
import { parseImportJson, type ImportGameInput, type ImportResponse } from '../lib/card-import';
import { LoadNotice } from './Notice';
import './CardImportPanel.css';

export default function CardImportPanel() {
  const [importFileName, setImportFileName] = useState<string | null>(null);
  const [importGames, setImportGames] = useState<ImportGameInput[] | null>(null);
  const [importOverwrite, setImportOverwrite] = useState(false);
  const [importBusy, setImportBusy] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);
  const [importResult, setImportResult] = useState<ImportResponse | null>(null);
  const [showMappings, setShowMappings] = useState(false);

  const runImport = async (games: ImportGameInput[], dryRun: boolean, overwrite: boolean) => {
    setImportBusy(true);
    setImportError(null);
    const res = await req.send<ImportResponse>(
      req.importGameCards({ games, dry_run: dryRun, overwrite }),
    );
    setImportBusy(false);
    if (!res.ok) {
      setImportError(res.message);
      return;
    }
    setImportResult(res.data);
  };

  const onImportFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setImportError(null);
    setImportResult(null);
    setShowMappings(false);
    try {
      const text = await file.text();
      const games = parseImportJson(text);
      setImportFileName(file.name);
      setImportGames(games);
      await runImport(games, true, importOverwrite);
    } catch (err) {
      setImportFileName(file.name);
      setImportGames(null);
      setImportError(err instanceof Error ? err.message : 'Could not parse JSON file.');
    }
  };

  const onOverwriteToggle = (next: boolean) => {
    setImportOverwrite(next);
    if (importGames !== null) {
      void runImport(importGames, true, next);
    }
  };

  const onCommitImport = () => {
    if (importGames === null || importBusy) return;
    void runImport(importGames, false, importOverwrite);
  };

  const clearImport = () => {
    setImportFileName(null);
    setImportGames(null);
    setImportResult(null);
    setImportError(null);
    setShowMappings(false);
  };

  return (
    <div className="cip-wrap">
      <div className="cip-head">
        <div>
          <h3 className="cip-title">Import card stats (JSON)</h3>
          <p className="muted cip-desc">
            Upload <code>ttacommunity_cards.json</code> from <code>tta-replay-capture/export.py</code> after exporting
            codes from <a href="#replay-codes">Replay codes</a>. Selecting a file runs a dry-run preview first, matching
            both tournament games and finished TTA Pulse matches by replay code and seats by exact seat, player name /
            alias, then finishing rank.
          </p>
        </div>
        <div className="cip-actions">
          <label className="btn-antique btn-compact cip-upload">
            Choose JSON file
            <input
              type="file"
              accept="application/json,.json"
              hidden
              disabled={importBusy}
              onChange={(e) => void onImportFile(e)}
            />
          </label>
          {importFileName !== null && (
            <button type="button" className="btn-antique btn-compact" disabled={importBusy} onClick={clearImport}>
              Clear
            </button>
          )}
        </div>
      </div>

      <label className="cip-check">
        <input
          type="checkbox"
          checked={importOverwrite}
          disabled={importBusy}
          onChange={(e) => onOverwriteToggle(e.target.checked)}
        />
        <span>Overwrite games that already have cards logged</span>
      </label>

      {importFileName !== null && (
        <p className="muted cip-file">
          File: <strong>{importFileName}</strong>
          {importBusy ? ' — checking against database…' : ''}
        </p>
      )}
      {importError && <LoadNotice message={importError} />}

      {importResult !== null && (
        <div className="cip-result">
          <div className="cip-summary">
            <span className="tag">{importResult.total_games} games in file</span>
            <span className="tag">{importResult.matched_games} matched</span>
            <span className="tag">
              {importResult.dry_run
                ? `${importResult.imported_games} to import / update`
                : `${importResult.imported_games} imported / updated`}
            </span>
            <span className="tag">{importResult.skipped_existing} skipped (already logged)</span>
            <span className="tag">{importResult.seats_imported} seats with cards</span>
            {importResult.unmatched_games > 0 && (
              <span className="tag">{importResult.unmatched_games} unmatched</span>
            )}
            {importResult.mismatched_seat_count > 0 && (
              <span className="tag">{importResult.mismatched_seat_count} seat mismatch</span>
            )}
          </div>
          <p className="muted cip-file">
            Seat resolution — explicit seat: <strong>{importResult.by_seat}</strong> · name/alias:{' '}
            <strong>{importResult.by_name}</strong> · rank fallback: <strong>{importResult.by_rank}</strong>
          </p>

          {importResult.unmatched_codes.length > 0 && (
            <p className="cip-warn">
              Unmatched replay codes (not in played games or finished Pulse matches yet):{' '}
              <code>{importResult.unmatched_codes.join(', ')}</code>
            </p>
          )}
          {importResult.mismatched_codes.length > 0 && (
            <p className="cip-warn">
              Seat-count mismatches: <code>{importResult.mismatched_codes.join(', ')}</code>
            </p>
          )}

          <div className="cip-buttons">
            {importResult.dry_run ? (
              <button
                type="button"
                className="btn-antique btn-primary"
                disabled={importBusy || importResult.imported_games === 0}
                onClick={onCommitImport}
              >
                {importBusy ? 'Importing…' : `Import ${importResult.imported_games} games`}
              </button>
            ) : (
              <span className="cip-notice" role="status">
                Imported {importResult.imported_games} games ({importResult.seats_imported} seats).
              </span>
            )}
            {importResult.mappings.length > 0 && (
              <button
                type="button"
                className="btn-antique btn-compact"
                onClick={() => setShowMappings((v) => !v)}
              >
                {showMappings
                  ? 'Hide mapping preview'
                  : `Show mapping preview (${importResult.mappings.length}${
                      importResult.matched_games > importResult.mappings.length ? ' shown' : ''
                    })`}
              </button>
            )}
          </div>

          {showMappings && importResult.mappings.length > 0 && (
            <div className="cip-table-wrap">
              <table className="cip-table">
                <thead>
                  <tr>
                    <th>Code</th>
                    <th>Game</th>
                    <th>Action</th>
                    <th>Seats</th>
                  </tr>
                </thead>
                <tbody>
                  {importResult.mappings.map((m) => (
                    <tr key={m.share_code}>
                      <td>
                        <code>{m.share_code}</code>
                      </td>
                      <td>
                        {m.game_name} <span className="muted">({m.date}{m.rated ? '' : ', unrated'})</span>
                      </td>
                      <td>{m.action}</td>
                      <td className="cip-seat-list">
                        {m.seats.map((s) => (
                          <span key={s.placement} className={`cip-seat-pill method-${s.method}`}>
                            #{s.placement} → Seat {s.seat} ({s.player}) [{s.method}]
                          </span>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
