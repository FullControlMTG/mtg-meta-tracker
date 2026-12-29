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
import { CharCount } from "@/components/CharCount";
import { AutoGrid, Cluster, Field, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./AnnouncementEditor.module.css";

const FIELDS = ["markdown", "color", "audiences", "locations"] as const;
type FieldName = (typeof FIELDS)[number];
const isField = (f: string): f is FieldName => (FIELDS as readonly string[]).includes(f);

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
  const [fieldErr, setFieldErr] = useState<{ field: FieldName; msg: string } | null>(null);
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

  const errFor = (f: FieldName) => (fieldErr?.field === f ? fieldErr.msg : undefined);
  // The fieldsets aren't Fields (a legend, not a label), so they render their own.
  const choiceErr = (msg: string | false | undefined) =>
    msg && <p className={styles.error}>{msg}</p>;

  return (
    <form onSubmit={save}>
      <Stack className={styles.form}>
        <Field label="Text (markdown)" htmlFor="ann-markdown" error={errFor("markdown")}>
          <textarea
            id="ann-markdown"
            value={markdown}
            onChange={(e) => setMarkdown(e.target.value)}
            rows={4}
            required
            aria-describedby="ann-markdown-count"
          />
          <CharCount id="ann-markdown-count" length={len} max={ANNOUNCEMENT_MAX_LEN} />
        </Field>

        <Field label="Color" htmlFor="ann-color" error={errFor("color")}>
          <Cluster>
            {ANNOUNCEMENT_PRESETS.map((p) => (
              <button
                key={p.color}
                type="button"
                className={styles.swatch}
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
              className={styles.colorInput}
              value={color}
              onChange={(e) => setColor(e.target.value.toLowerCase())}
            />
            <code>{color}</code>
          </Cluster>
        </Field>

        <fieldset className={styles.choices}>
          <legend>Audience</legend>
          <Stack gap="xs">
            <Cluster gap="xs">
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
            </Cluster>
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
            {choiceErr(audiences.length === 0 && "Pick at least one.")}
            {choiceErr(errFor("audiences"))}
          </Stack>
        </fieldset>

        <fieldset className={styles.choices}>
          <legend>Shown on</legend>
          <Stack gap="xs">
            <AutoGrid min="10rem" gap="xs">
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
            </AutoGrid>
            {choiceErr(locations.length === 0 && "Pick at least one.")}
            {choiceErr(errFor("locations"))}
          </Stack>
        </fieldset>

        {neverShows ? (
          <p className={cx(styles.warning, styles.strong)} role="status">
            This banner will never show: {audiencePhrase} can&apos;t reach any of the chosen
            locations.
          </p>
        ) : (
          unreachable.length > 0 && (
            <ul className={styles.warning} role="status">
              {unreachable.map((l) => (
                <li key={l}>
                  {locationLabel(l)} isn&apos;t shown to {audiencePhrase}.
                </li>
              ))}
            </ul>
          )
        )}

        <label className="form-check">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
          />
          Enabled
        </label>

        <Stack gap="xs">
          <label>Preview</label>
          {markdown.trim() ? (
            <AnnouncementBanner
              preview
              announcement={{ id: "preview", markdown, color, revision: 0 }}
            />
          ) : (
            <p className={cx("muted", styles.note)}>Nothing to preview yet.</p>
          )}
        </Stack>

        {initial && (
          <p className={cx("muted", styles.small)}>
            Saving a change to the text, color, audience or locations shows this banner
            again to anyone who dismissed it.
          </p>
        )}
        {err && <p className={styles.fail}>{err}</p>}

        <Cluster justify="end">
          <button type="button" className="ghost-button" onClick={onCancel}>
            Cancel
          </button>
          <button className="button" disabled={!canSave}>
            {busy ? "Saving…" : initial ? "Save" : "Create"}
          </button>
        </Cluster>
      </Stack>
    </form>
  );
}
