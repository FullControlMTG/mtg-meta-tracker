"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { apiGetNoStore, apiPost, apiPatch, apiDelete, type PublicUser } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { PasswordInput } from "@/components/PasswordInput";

const ROLES = ["user", "admin"] as const;

// Existing accounts: change roles, delete, reset passwords. Access is gated by
// app/admin/layout.tsx; useSession here only supplies me.id for the self-checks.
export default function ManageUsersPage() {
  const { me } = useSession();
  const [users, setUsers] = useState<PublicUser[]>([]);
  const [err, setErr] = useState<string | null>(null);

  function refresh() {
    apiGetNoStore<PublicUser[]>("/users")
      .then((us) => setUsers(us ?? []))
      .catch(() => setUsers([]));
  }
  useEffect(refresh, []);

  async function changeRole(u: PublicUser, next: string) {
    setErr(null);
    try {
      await apiPatch(`/users/${u.id}`, { role: next });
      refresh();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  async function remove(u: PublicUser) {
    if (!window.confirm(`Delete ${u.username}? Their decks are deleted too. This cannot be undone.`)) return;
    setErr(null);
    try {
      await apiDelete(`/users/${u.id}`);
      refresh();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  return (
    <main className="container" style={{ maxWidth: 820 }}>
      <div style={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", gap: "1rem", flexWrap: "wrap" }}>
        <h1>Manage users</h1>
        <Link href="/admin/users/add" className="button">
          Add user
        </Link>
      </div>

      {err && <p style={{ color: "var(--bad)" }}>{err}</p>}

      <ul className="row-list" style={{ marginTop: "1rem" }}>
        {users.map((u) => (
          <UserRow
            key={u.id}
            user={u}
            isMe={u.id === me?.id}
            onRoleChange={(next) => changeRole(u, next)}
            onDelete={() => remove(u)}
            onError={setErr}
          />
        ))}
      </ul>
    </main>
  );
}

// One account on one line: name, then its actions at the end of the row. The name is
// the part that gives way, so the role, password and delete controls stay on screen at
// 375px. Resetting a password opens its form under the row rather than in it, since an
// input and two buttons don't fit on one line — the li carries the divider so the form
// reads as part of the same account.
function UserRow({
  user,
  isMe,
  onRoleChange,
  onDelete,
  onError,
}: {
  user: PublicUser;
  isMe: boolean;
  onRoleChange: (next: string) => void;
  onDelete: () => void;
  onError: (msg: string | null) => void;
}) {
  const [resetting, setResetting] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  return (
    <li style={{ borderBottom: "1px solid var(--border)" }}>
      <div className="row" style={{ borderBottom: "none" }}>
        <span className="row-title" title={`${user.display_name} @${user.username}`}>
          <Link href={`/${user.username}`}>{user.display_name}</Link>{" "}
          <span className="muted" style={{ fontWeight: 400 }}>
            @{user.username}
          </span>
        </span>
        {isMe && (
          <span className="row-meta">
            <span className="pill">you</span>
          </span>
        )}
        <span
          className="row-aside"
          style={{ display: "inline-flex", alignItems: "center", gap: "0.4rem" }}
        >
          <select
            value={user.role}
            onChange={(e) => onRoleChange(e.target.value)}
            aria-label={`Role for ${user.username}`}
            // Demoting yourself would lock you out of this page.
            disabled={isMe}
            style={{ width: "auto", padding: "0.25rem 0.4rem", fontSize: "0.82rem" }}
          >
            {ROLES.map((r) => (
              <option key={r} value={r}>
                {r}
              </option>
            ))}
          </select>
          {!isMe && (
            <>
              <button
                type="button"
                className="ghost-button"
                onClick={() => {
                  setMsg(null);
                  setResetting((r) => !r);
                }}
                aria-expanded={resetting}
                aria-label={`Set new password for ${user.username}`}
              >
                Password
              </button>
              <button
                type="button"
                className="ghost-button"
                onClick={onDelete}
                aria-label={`Delete ${user.username}`}
                style={{ color: "var(--bad)", borderColor: "var(--bad)" }}
              >
                Delete
              </button>
            </>
          )}
        </span>
      </div>
      {resetting && (
        <ResetPassword
          user={user}
          onError={onError}
          onDone={(m) => {
            setMsg(m);
            setResetting(false);
          }}
          onCancel={() => setResetting(false)}
        />
      )}
      {msg && (
        <p className="muted" style={{ margin: "0 0 0.5rem", fontSize: "0.85rem" }}>
          {msg}
        </p>
      )}
    </li>
  );
}

// Sets a new password for another user without knowing their current one — the way back
// in for someone who forgot theirs. Their sessions are dropped server-side.
function ResetPassword({
  user,
  onError,
  onDone,
  onCancel,
}: {
  user: PublicUser;
  onError: (msg: string | null) => void;
  onDone: (msg: string) => void;
  onCancel: () => void;
}) {
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    onError(null);
    try {
      await apiPost(`/users/${user.id}/password`, { new_password: password });
      setPassword("");
      onDone(
        `New password set. Give it to ${user.username} — they are signed out until they use it.`,
      );
    } catch (e) {
      onError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={submit}
      style={{ margin: "0 0 0.5rem", display: "flex", gap: "0.5rem", flexWrap: "wrap" }}
    >
      <PasswordInput value={password} onChange={setPassword} placeholder="New password" minLength={8} required style={{ width: 220 }} />
      <button className="button" disabled={busy}>
        {busy ? "Saving…" : "Save"}
      </button>
      <button
        type="button"
        className="button"
        onClick={() => {
          setPassword("");
          onCancel();
        }}
        style={{ background: "var(--surface)", color: "var(--text)", border: "1px solid var(--border)" }}
      >
        Cancel
      </button>
    </form>
  );
}
