"use client";

import { useState } from "react";
import type { ReactNode } from "react";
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

// Mirrors the backend's limit (D6), so the add button stops where the server would
// reject the save instead of after.
const MAX_LINKS = 6;
// The invalid_field paths this form has an input for. A field outside it (a future
// server rule) falls back to the notice at the top rather than vanishing.
const INLINE_FIELD =
  /^(display_name|bio|avatar_url|pronouns|location|social_links(\[\d+\]\.(label|url))?)$/;

interface Draft {
  display_name: string;
  bio: string;
  avatar_url: string;
  pronouns: string;
  location: string;
  social_links: SocialLink[];
}

function draftOf(p: Profile): Draft {
  return {
    display_name: p.user.display_name ?? "",
    bio: p.user.bio ?? "",
    avatar_url: p.user.avatar_url ?? "",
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

  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));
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
            <button type="submit" form="profile-editor" className="button" disabled={busy}>
              {busy ? "Saving…" : "Save"}
            </button>
          </>
        }
      >
        <form id="profile-editor" onSubmit={save}>
          {error !== null && badField === null && <ConflictNotice error={error} />}

          <Field id="pe-name" label="Display name" error={fieldError("display_name")}>
            <input
              id="pe-name"
              value={draft.display_name}
              onChange={(e) => set("display_name", e.target.value)}
              maxLength={60}
              required
            />
          </Field>
          <Field id="pe-bio" label="Bio" error={fieldError("bio")}>
            <textarea
              id="pe-bio"
              rows={4}
              value={draft.bio}
              onChange={(e) => set("bio", e.target.value)}
              maxLength={1000}
            />
          </Field>
          <Field id="pe-avatar" label="Avatar URL (https)" error={fieldError("avatar_url")}>
            <input
              id="pe-avatar"
              type="url"
              value={draft.avatar_url}
              onChange={(e) => set("avatar_url", e.target.value)}
              placeholder="https://…"
            />
          </Field>
          <div style={{ display: "flex", gap: "0.75rem", flexWrap: "wrap" }}>
            <div style={{ flex: "1 1 160px" }}>
              <Field id="pe-pronouns" label="Pronouns" error={fieldError("pronouns")}>
                <input
                  id="pe-pronouns"
                  value={draft.pronouns}
                  onChange={(e) => set("pronouns", e.target.value)}
                  maxLength={40}
                />
              </Field>
            </div>
            <div style={{ flex: "1 1 160px" }}>
              <Field id="pe-location" label="Location" error={fieldError("location")}>
                <input
                  id="pe-location"
                  value={draft.location}
                  onChange={(e) => set("location", e.target.value)}
                  maxLength={80}
                />
              </Field>
            </div>
          </div>

          <label>Social links</label>
          <p className="muted" style={{ margin: "0 0 0.4rem", fontSize: "0.8rem" }}>
            Archidekt, Moxfield, YouTube, X/Twitter, Instagram or Facebook. Up to{" "}
            {MAX_LINKS}.
          </p>
          {fieldError("social_links")}
          {draft.social_links.map((l, i) => (
            <div key={i} style={{ marginBottom: "0.5rem" }}>
              <div style={{ display: "flex", gap: "0.4rem", alignItems: "center" }}>
                <input
                  aria-label={`Link ${i + 1} label`}
                  value={l.label}
                  onChange={(e) => setLink(i, { label: e.target.value })}
                  placeholder="Label"
                  maxLength={40}
                  required
                  style={{ flex: "0 1 35%" }}
                />
                <input
                  aria-label={`Link ${i + 1} URL`}
                  type="url"
                  value={l.url}
                  onChange={(e) => setLink(i, { url: e.target.value })}
                  placeholder="https://moxfield.com/users/…"
                  required
                  style={{ flex: 1 }}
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
            </div>
          ))}
          <button
            type="button"
            className="ghost-button"
            disabled={draft.social_links.length >= MAX_LINKS}
            onClick={() =>
              set("social_links", [...draft.social_links, { label: "", url: "" }])
            }
          >
            Add link
          </button>
        </form>
      </Modal>
    </>
  );
}

function Field({
  id,
  label,
  error,
  children,
}: {
  id: string;
  label: string;
  error: ReactNode;
  children: ReactNode;
}) {
  return (
    <div>
      <label htmlFor={id}>{label}</label>
      {children}
      {error}
    </div>
  );
}
