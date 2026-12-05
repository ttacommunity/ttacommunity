/** The sheet that sets a video's tags and its game: the game's id, or its share code and players when we do not hold it yet. */
import { useRef, useState, type SubmitEvent } from 'react';
import GameCodeField from '@ttac/shared/GameCodeField';
import Sheet, { SheetSection } from '@ttac/shared/Sheet';
import ToggleGroup from '@ttac/shared/ToggleGroup';
import { videoTagGroups } from '@ttac/shared/video-tags';
import * as req from '../lib/admin-requests';
import { taggingBody, taggingForm, type AdminVideo, type TaggingForm } from '../lib/admin-movies';
import { refused, type Outcome } from '../lib/outcome';
import Notice from './Notice';

interface Props {
  video: AdminVideo;
  opener: HTMLElement;
  /** Runs once the tagging is saved. */
  onSaved: (message: string) => void;
  onClose: () => void;
}

export default function VideoTaggingSheet({ video, opener, onSaved, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [form, setForm] = useState<TaggingForm>(() => taggingForm(video));
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const id = `video-tagging-${video.video_id}`;
  const change = (c: Partial<TaggingForm>) => setForm({ ...form, ...c });
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const b = taggingBody(form);
    if (!b.ok) return setOutcome(refused(b.message, id));
    const r = await req.send(req.setVideoTagging(video.video_id, b.body));
    if (!r.ok) return setOutcome(refused(r.message, id));
    onSaved(`Saved “${video.title}”'s tags and game.`);
    dialog.current?.close();
  };

  return (
    <Sheet
      dialog={dialog}
      id={id}
      title={video.title}
      opener={opener}
      onClose={onClose}
      actions={
        <>
          <button type="button" className="btn-quiet" onClick={() => dialog.current?.close()}>
            Cancel
          </button>
          <button type="submit" form={`${id}-form`} className="btn-antique">
            Save
          </button>
        </>
      }
    >
      <form id={`${id}-form`} className="sheet-body" onSubmit={(e) => void save(e)}>
        <SheetSection title="Tags">
          {videoTagGroups.map((g) => (
            <ToggleGroup
              key={g.kind}
              label={g.kind}
              options={g.tags.map((t) => ({ value: t, label: t }))}
              chosen={new Set<string>(form.tags.filter((t) => g.tags.includes(t)))}
              onChange={(chosen) => change({ tags: [...form.tags.filter((t) => !g.tags.includes(t)), ...g.tags.filter((t) => chosen.has(t))] })}
            />
          ))}
        </SheetSection>
        <SheetSection title="Game">
          <p className="muted">
            The game's id when we hold it. Otherwise its share code, and its players in starting order as the video shows them: a recheck ties the video to
            the game once it is in our data. A casual or old game we will never hold keeps its code.
          </p>
          <div className="field-row">
            <label>
              Game id
              <input className="input-antique" inputMode="numeric" value={form.game} onChange={(e) => change({ game: e.target.value })} />
            </label>
            <GameCodeField label="Share code" value={form.code} onChange={(code) => change({ code })} />
          </div>
          <div className="field-row">
            {form.players.map((p, i) => (
              <label key={i}>
                Player {i + 1}
                <input className="input-antique" value={p} maxLength={200} onChange={(e) => change({ players: form.players.map((x, j) => (j === i ? e.target.value : x)) })} />
              </label>
            ))}
          </div>
        </SheetSection>
        <SheetSection title="Note">
          <div className="field-row">
            <label>
              How the game was found (admin only)
              <textarea className="input-antique" value={form.note} maxLength={500} rows={2} onChange={(e) => change({ note: e.target.value })} />
            </label>
          </div>
        </SheetSection>
        <Notice outcome={outcome} onClose={() => setOutcome(null)} />
      </form>
    </Sheet>
  );
}
