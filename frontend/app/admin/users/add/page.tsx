"use client";

import { useState } from "react";
import { apiPost } from "@/lib/api";
import { PasswordInput } from "@/components/PasswordInput";
import { Cluster, Field, FieldRow, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

const ROLES = ["user", "admin"] as const;

// Create an account. There is no public signup, so this is how everyone but the first
// admin gets in. Access is gated by app/admin/layout.tsx.
export default function AddUserPage() {
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<string>("user");
  const [err, setErr] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    setMsg(null);
    try {
      await apiPost("/admin/users", { username, display_name: displayName, email, password, role });
      setMsg(`Created ${username}. Give them the password — they can change it under Settings.`);
      setUsername("");
      setDisplayName("");
      setEmail("");
      setPassword("");
      setRole("user");
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Stack as="main" className={cx("container", styles.page)} gap="sm">
      <h1>Add user</h1>
      <form onSubmit={create} className="card">
        <Stack>
          <FieldRow>
            <Field label="Username" htmlFor="username">
              <input
                id="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="off"
                required
              />
            </Field>

            <Field label="Display name (optional)" htmlFor="display">
              <input
                id="display"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="Defaults to the username"
              />
            </Field>
          </FieldRow>

          <Field label="Email (optional)" htmlFor="email">
            <input
              id="email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>

          <Field
            label="Password"
            htmlFor="password"
            hint="At least 8 characters. Reveal it to hand it over; they can change it later."
          >
            <PasswordInput
              id="password"
              value={password}
              onChange={setPassword}
              minLength={8}
              required
            />
          </Field>

          <Field label="Role" htmlFor="role">
            <select id="role" value={role} onChange={(e) => setRole(e.target.value)}>
              {ROLES.map((r) => (
                <option key={r} value={r}>
                  {r}
                </option>
              ))}
            </select>
          </Field>

          {err && <p className={styles.error}>{err}</p>}
          {msg && <p className="muted">{msg}</p>}

          <Cluster>
            <button className="button" disabled={busy}>
              {busy ? "Creating…" : "Create user"}
            </button>
          </Cluster>
        </Stack>
      </form>
    </Stack>
  );
}
