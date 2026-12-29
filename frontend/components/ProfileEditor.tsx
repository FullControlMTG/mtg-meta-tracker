"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import {
  isApiError,
  updateProfile,
  type InvalidFieldDetails,
  type Profile,
  type SocialLink,
} from "@/lib/api";
import { ConflictNotice } from "@/components/ConflictNotice";
import { Modal } from "@/components/Modal";
import { Field, FieldRow, Stack } from "@/components/layout";
import styles from "./ProfileEditor.module.css";

// Mirrors the backend's limit (D6), so the add button stops where the server would
// reject the save instead of after.
const MAX_LINKS = 6;
// The invalid_field paths this form has an input for. A field outside it (a future
// server rule) falls back to the notice at the top rather than vanishing.
const INLINE_FIELD =
  /^(display_name|bio|pronouns|location|social_links(\[\d+\]\.(label|url))?)$/;

interface Draft {
  display_name: string;
  bio: string;
  pronouns: string;
  location: string;
  social_links: SocialLink[];
}

function draftOf(p: Profile): Draft {
  return {
    display_name: p.user.display_name ?? "",
    bio: p.user.bio ?? "",
    pronouns: p.profile.pronouns ?? "",
    location: p.profile.location ?? "",
    social_links: p.profile.social_links.map((l) => ({ ...l })),
  };
}

// The owner's "Edit profile" button and its modal. Every PUT /me/profile field is sent
// on each save — the form shows them all, so what's on screen is what gets stored.
export function ProfileEditor({ profile }: { profile: Profile }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<Draft>(() => draftOf(profile));
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  const set = <K extends keyof Draft>(k: K, v: Draft[K]) =>
    setDraft((d) => ({ ...d, [k]: v }));
  const setLink = (i: number, patch: Partial<SocialLink>) =>
    set(
      "social_links",
      draft.social_links.map((l, j) => (j === i ? { ...l, ...patch } : l)),
    );

  function openEditor() {
    // Start from the saved profile each time, so a cancelled edit doesn't linger.
    setDraft(draftOf(profile));
    setError(null);
    setOpen(true);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await updateProfile(draft);
      setOpen(false);
      // Re-render the server page with the saved data, no full reload.
      router.refresh();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  }

  // An invalid_field error belongs under its input; anything else goes in the notice.
  const invalid = isApiError(error, "invalid_field")
    ? (error.details as InvalidFieldDetails | undefined)?.field
    : undefined;
  const badField = invalid && INLINE_FIELD.test(invalid) ? invalid : null;
  const fieldError = (field: string) =>
    badField === field ? <ConflictNotice error={error} /> : null;

  return (
    <>
      <button type="button" className="ghost-button" onClick={openEditor}>
        Edit profile
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Edit profile"
        footer={
          <>
            <button type="button" className="ghost-button" onClick={() => setOpen(false)}>
              Cancel
            </button>
            <button
              type="submit"
              form="profile-editor"
              className="button"
              disabled={busy}
            >
              {busy ? "Saving…" : "Save"}
            </button>
          </>
        }
      >
        <form id="profile-editor" onSubmit={save}>
          <Stack gap="md">
            {error !== null && badField === null && <ConflictNotice error={error} />}

            {/* A field's error is a ConflictNotice — its own role="alert" block — so it
                goes in as a child under the control, not as Field's `error` text. */}
            <Field htmlFor="pe-name" label="Display name">
              <input
                id="pe-name"
                value={draft.display_name}
                onChange={(e) => set("display_name", e.target.value)}
                maxLength={60}
                required
              />
              {fieldError("display_name")}
            </Field>
            <Field htmlFor="pe-bio" label="Bio">
              <textarea
                id="pe-bio"
                rows={4}
                value={draft.bio}
                onChange={(e) => set("bio", e.target.value)}
                maxLength={1000}
              />
              {fieldError("bio")}
            </Field>
            <FieldRow>
              <Field htmlFor="pe-pronouns" label="Pronouns">
                <input
                  id="pe-pronouns"
                  value={draft.pronouns}
                  onChange={(e) => set("pronouns", e.target.value)}
                  maxLength={40}
                />
                {fieldError("pronouns")}
              </Field>
              <Field htmlFor="pe-location" label="Location">
                <input
                  id="pe-location"
                  value={draft.location}
                  onChange={(e) => set("location", e.target.value)}
                  maxLength={80}
                />
                {fieldError("location")}
              </Field>
            </FieldRow>

            <Stack gap="sm">
              <Stack gap="xs">
                <label>Social links</label>
                <p className={styles.hint}>
                  Archidekt, Moxfield, YouTube, X/Twitter, Instagram or Facebook. Up to{" "}
                  {MAX_LINKS}.
                </p>
                {fieldError("social_links")}
              </Stack>
              {draft.social_links.map((l, i) => (
                <Stack key={i} gap="xs">
                  <div className={styles.linkRow}>
                    <input
                      aria-label={`Link ${i + 1} label`}
                      value={l.label}
                      onChange={(e) => setLink(i, { label: e.target.value })}
                      placeholder="Label"
                      maxLength={40}
                      required
                      className={styles.linkLabel}
                    />
                    <input
                      aria-label={`Link ${i + 1} URL`}
                      type="url"
                      value={l.url}
                      onChange={(e) => setLink(i, { url: e.target.value })}
                      placeholder="https://moxfield.com/users/…"
                      required
                      className={styles.linkUrl}
                    />
                    <button
                      type="button"
                      className="ghost-button"
                      aria-label={`Remove link ${i + 1}`}
                      onClick={() =>
                        set(
                          "social_links",
                          draft.social_links.filter((_, j) => j !== i),
                        )
                      }
                    >
                      Remove
                    </button>
                  </div>
                  {fieldError(`social_links[${i}].label`)}
                  {fieldError(`social_links[${i}].url`)}
                </Stack>
              ))}
              <button
                type="button"
                className={`ghost-button ${styles.add}`}
                disabled={draft.social_links.length >= MAX_LINKS}
                onClick={() =>
                  set("social_links", [...draft.social_links, { label: "", url: "" }])
                }
              >
                Add link
              </button>
            </Stack>
          </Stack>
        </form>
      </Modal>
    </>
  );
}
