"use client";

import { useState } from "react";
import Link from "next/link";
import { apiPost } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { AvatarPicker } from "@/components/AvatarPicker";
import { Field, Stack } from "@/components/layout";
import styles from "./page.module.css";

export default function SettingsPage() {
  const { me } = useSession();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setMsg(null);
    if (next !== confirm) {
      setErr("The new passwords do not match.");
      return;
    }
    setBusy(true);
    try {
      // The backend replaces our session as part of this call, so we stay signed in.
      await apiPost(`/users/${me!.id}/password`, {
        current_password: current,
        new_password: next,
      });
      setMsg("Password changed.");
      setCurrent("");
      setNext("");
      setConfirm("");
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  if (me === undefined) return <main className="container">Loading…</main>;
  if (me === null) {
    return (
      <>
        <SessionAnnouncementBanners locations={["settings"]} />
        <Stack as="main" gap="sm" className="container">
          <h1>Settings</h1>
          <p>
            You need to <Link href="/login">sign in</Link> to change your settings.
          </p>
        </Stack>
      </>
    );
  }

  return (
    <>
      <SessionAnnouncementBanners locations={["settings"]} />
      <Stack as="main" gap="md" className={`container ${styles.page}`}>
        <Stack gap="sm">
          <h1>Settings</h1>
          <p className={`muted ${styles.signedIn}`}>
            Signed in as <Link href={`/${me.username}`}>@{me.username}</Link>.
          </p>
        </Stack>

        <AvatarPicker me={me} />

        {/* The Stack is inside the form: it passes no props, and the form needs onSubmit. */}
        <form onSubmit={submit} className="card">
          <Stack gap="md">
            <h2>Change password</h2>

            <Field label="Current password" htmlFor="current">
              <input
                id="current"
                type="password"
                value={current}
                onChange={(e) => setCurrent(e.target.value)}
                autoComplete="current-password"
                required
              />
            </Field>

            <Field label="New password" htmlFor="next">
              <input
                id="next"
                type="password"
                value={next}
                onChange={(e) => setNext(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </Field>

            <Field
              label="Confirm new password"
              htmlFor="confirm"
              hint="At least 8 characters. Changing it signs out your other devices."
            >
              <input
                id="confirm"
                type="password"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </Field>

            {err && <p className={styles.error}>{err}</p>}
            {msg && <p className="muted">{msg}</p>}

            <button className={`button ${styles.submit}`} disabled={busy}>
              {busy ? "Saving…" : "Change password"}
            </button>
          </Stack>
        </form>
      </Stack>
    </>
  );
}
