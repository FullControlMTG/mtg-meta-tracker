"use client";

import { useState } from "react";
import {
  createAnnouncement,
  isApiError,
  updateAnnouncement,
  type Announcement,
  type AnnouncementAudience,
  type AnnouncementLocation,
  type InvalidFieldDetails,
} from "@/lib/api";
import {
  ANNOUNCEMENT_AUDIENCES,
  ANNOUNCEMENT_LOCATIONS,
  ANNOUNCEMENT_MAX_LEN,
  ANNOUNCEMENT_PRESETS,
  AUDIENCE_SHORTCUTS,
  announcementLength,
  inEnumOrder,
  locationLabel,
  unreachableLocations,
} from "@/lib/announcements";
import { AnnouncementBanner } from "@/components/AnnouncementBanner";

const FIELDS = ["markdown", "color", "audiences", "locations"] as const;
type Field = (typeof FIELDS)[number];
const isField = (f: string): f is Field => (FIELDS as readonly string[]).includes(f);

// Ticks or unticks one value of a multi-select, keeping the set in enum order.
function toggled<T extends string>(
  all: readonly { value: T }[],
  set: T[],
  v: T,
  on: boolean,
) {
  return inEnumOrder(all, on ? [...set, v] : set.filter((x) => x !== v));
}

const REASONS: Record<string, string> = {
  required: "Required.",
  too_long: `At most ${ANNOUNCEMENT_MAX_LEN} characters.`,
  invalid: "Not a valid value.",
};

// Create (no `initial`) or edit one banner. The preview is the real AnnouncementBanner,
// so what the admin sees here is what the root page renders.
export function AnnouncementEditor({
  initial,
  onSaved,
  onCancel,
}: {
  initial?: Announcement;
  onSaved: (a: Announcement) => void;
  onCancel: () => void;
}) {
  const [markdown, setMarkdown] = useState(initial?.markdown ?? "");
  const [color, setColor] = useState(initial?.color ?? ANNOUNCEMENT_PRESETS[0].color);
  const [audiences, setAudiences] = useState<AnnouncementAudience[]>(
    initial?.audiences ?? [...AUDIENCE_SHORTCUTS[0].audiences],
  );
  const [locations, setLocations] = useState<AnnouncementLocation[]>(
    initial?.locations ?? [],
  );
  // Created off, so a draft is previewed before it goes live.
  const [enabled, setEnabled] = useState(initial?.enabled ?? false);
  const [busy, setBusy] = useState(false);
  const [fieldErr, setFieldErr] = useState<{ field: Field; msg: string } | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const len = announcementLength(markdown);
  const tooLong = len > ANNOUNCEMENT_MAX_LEN;
  const missingChoice = audiences.length === 0 || locations.length === 0;
  const canSave = !busy && !tooLong && markdown.trim() !== "" && !missingChoice;
  // Warnings only: an unreachable location is useless but harmless, so it never blocks
  // Save. With no audience ticked the "Pick at least one" error already says enough.
  const unreachable =
    audiences.length > 0 ? unreachableLocations(audiences, locations) : [];
  const neverShows = unreachable.length > 0 && unreachable.length === locations.length;
  const audiencePhrase = ANNOUNCEMENT_AUDIENCES.filter((a) => audiences.includes(a.value))
    .map((a) => a.phrase)
    .join(" or ");

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    setFieldErr(null);
    const body = { markdown, color, audiences, locations, enabled };
    try {
      // The server bumps the revision only when markdown, color, audiences or locations
      // actually change, so sending the unchanged ones on an edit is harmless.
      const saved = initial
        ? await updateAnnouncement(initial.id, body)
        : await createAnnouncement(body);
      onSaved(saved);
    } catch (e) {
      if (isApiError(e, "invalid_field")) {
        const d = e.details as InvalidFieldDetails | undefined;
        if (d && isField(d.field)) {
          setFieldErr({ field: d.field, msg: REASONS[d.reason] ?? e.message });
          return;
        }
      }
      setErr(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  const errFor = (f: Field) =>
    fieldErr?.field === f && <p className="announcement-field-error">{fieldErr.msg}</p>;

  return (
    <form onSubmit={save}>
      <label htmlFor="ann-markdown" style={{ marginTop: 0 }}>
        Text (markdown)
      </label>
      <textarea
        id="ann-markdown"
        value={markdown}
        onChange={(e) => setMarkdown(e.target.value)}
        rows={4}
        required
        aria-describedby="ann-markdown-count"
      />
      <p
        id="ann-markdown-count"
        className="muted announcement-count"
        style={tooLong ? { color: "var(--bad)" } : undefined}
      >
        {len} / {ANNOUNCEMENT_MAX_LEN}
      </p>
      {errFor("markdown")}

      <label htmlFor="ann-color">Color</label>
      <div className="announcement-colors">
        {ANNOUNCEMENT_PRESETS.map((p) => (
          <button
            key={p.color}
            type="button"
            className="announcement-swatch"
            aria-pressed={color === p.color}
            aria-label={`${p.label} ${p.color}`}
            title={p.label}
            style={{ background: p.color }}
            onClick={() => setColor(p.color)}
          />
        ))}
        <input
          id="ann-color"
          type="color"
          className="announcement-color-input"
          value={color}
          onChange={(e) => setColor(e.target.value.toLowerCase())}
        />
        <code>{color}</code>
      </div>
      {errFor("color")}

      <fieldset className="announcement-choices">
        <legend>Audience</legend>
        <div className="announcement-shortcuts">
          {AUDIENCE_SHORTCUTS.map((sc) => (
            <button
              key={sc.label}
              type="button"
              className="ghost-button"
              onClick={() => setAudiences([...sc.audiences])}
            >
              {sc.label}
            </button>
          ))}
        </div>
        {ANNOUNCEMENT_AUDIENCES.map((a) => (
          <label key={a.value} className="form-check">
            <input
              type="checkbox"
              checked={audiences.includes(a.value)}
              onChange={(e) =>
                setAudiences(
                  toggled(ANNOUNCEMENT_AUDIENCES, audiences, a.value, e.target.checked),
                )
              }
            />
            {a.label}
          </label>
        ))}
        {audiences.length === 0 && (
          <p className="announcement-field-error">Pick at least one.</p>
        )}
        {errFor("audiences")}
      </fieldset>

      <fieldset className="announcement-choices">
        <legend>Shown on</legend>
        <div className="announcement-locations">
          {ANNOUNCEMENT_LOCATIONS.map((l) => (
            <label key={l.value} className="form-check">
              <input
                type="checkbox"
                checked={locations.includes(l.value)}
                onChange={(e) =>
                  setLocations(
                    toggled(ANNOUNCEMENT_LOCATIONS, locations, l.value, e.target.checked),
                  )
                }
              />
              {l.label}
            </label>
          ))}
        </div>
        {locations.length === 0 && (
          <p className="announcement-field-error">Pick at least one.</p>
        )}
        {errFor("locations")}
      </fieldset>

      {neverShows ? (
        <p className="announcement-warning is-strong" role="status">
          This banner will never show: {audiencePhrase} can&apos;t reach any of the chosen
          locations.
        </p>
      ) : (
        unreachable.length > 0 && (
          <ul className="announcement-warning" role="status">
            {unreachable.map((l) => (
              <li key={l}>
                {locationLabel(l)} isn&apos;t shown to {audiencePhrase}.
              </li>
            ))}
          </ul>
        )
      )}

      <label className="form-check">
        <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
        Enabled
      </label>

      <label>Preview</label>
      {markdown.trim() ? (
        <AnnouncementBanner preview announcement={{ id: "preview", markdown, color, revision: 0 }} />
      ) : (
        <p className="muted" style={{ margin: 0, fontSize: "0.85rem" }}>
          Nothing to preview yet.
        </p>
      )}

      {initial && (
        <p className="muted" style={{ margin: "0.75rem 0 0", fontSize: "0.8rem" }}>
          Saving a change to the text, color, audience or locations shows this banner
          again to anyone who dismissed it.
        </p>
      )}
      {err && <p style={{ color: "var(--bad)", margin: "0.75rem 0 0" }}>{err}</p>}

      <div className="announcement-editor-actions">
        <button type="button" className="ghost-button" onClick={onCancel}>
          Cancel
        </button>
        <button className="button" disabled={!canSave}>
          {busy ? "Saving…" : initial ? "Save" : "Create"}
        </button>
      </div>
    </form>
  );
}
