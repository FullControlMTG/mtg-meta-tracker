"use client";

import { useState } from "react";
import {
  createAnnouncement,
  isApiError,
  updateAnnouncement,
  type Announcement,
  type AnnouncementAudience,
  type InvalidFieldDetails,
} from "@/lib/api";
import {
  ANNOUNCEMENT_AUDIENCES,
  ANNOUNCEMENT_MAX_LEN,
  ANNOUNCEMENT_PRESETS,
  announcementLength,
} from "@/lib/announcements";
import { AnnouncementBanner } from "@/components/AnnouncementBanner";

type Field = "markdown" | "color" | "audience";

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
  const [audience, setAudience] = useState<AnnouncementAudience>(
    initial?.audience ?? "everyone",
  );
  // Created off, so a draft is previewed before it goes live.
  const [enabled, setEnabled] = useState(initial?.enabled ?? false);
  const [busy, setBusy] = useState(false);
  const [fieldErr, setFieldErr] = useState<{ field: Field; msg: string } | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const len = announcementLength(markdown);
  const tooLong = len > ANNOUNCEMENT_MAX_LEN;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    setFieldErr(null);
    const body = { markdown, color, audience, enabled };
    try {
      // The server bumps the revision only when markdown, color or audience actually
      // change, so sending the unchanged ones on an edit is harmless.
      const saved = initial
        ? await updateAnnouncement(initial.id, body)
        : await createAnnouncement(body);
      onSaved(saved);
    } catch (e) {
      if (isApiError(e, "invalid_field")) {
        const d = e.details as InvalidFieldDetails | undefined;
        if (d && (d.field === "markdown" || d.field === "color" || d.field === "audience")) {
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

      <label htmlFor="ann-audience">Audience</label>
      <select
        id="ann-audience"
        value={audience}
        onChange={(e) => setAudience(e.target.value as AnnouncementAudience)}
      >
        {ANNOUNCEMENT_AUDIENCES.map((a) => (
          <option key={a.value} value={a.value}>
            {a.label}
          </option>
        ))}
      </select>
      {errFor("audience")}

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
          Saving a change to the text, color or audience shows this banner again to anyone
          who dismissed it.
        </p>
      )}
      {err && <p style={{ color: "var(--bad)", margin: "0.75rem 0 0" }}>{err}</p>}

      <div className="announcement-editor-actions">
        <button type="button" className="ghost-button" onClick={onCancel}>
          Cancel
        </button>
        <button className="button" disabled={busy || tooLong || !markdown.trim()}>
          {busy ? "Saving…" : initial ? "Save" : "Create"}
        </button>
      </div>
    </form>
  );
}
