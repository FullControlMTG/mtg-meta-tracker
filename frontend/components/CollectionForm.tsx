"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { apiGetOptional, apiPost, createCube, type PublicUser } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { COLLECTION_TYPES, type CollectionType } from "@/lib/collections";
import { MemberRow, UserSearch } from "@/components/UserSearch";

// The create-collection form behind /collections/new. Cube is the only type, so submit
// always creates a cube; the Type select and the per-type invites switch are the seams
// a later type plugs into (see lib/collections.ts).
export function CollectionForm({
  me,
  initialType,
}: {
  me: PublicUser;
  initialType: CollectionType;
}) {
  const router = useRouter();
  const [type, setType] = useState<CollectionType>(initialType);
  // Everyone but the caller, for the "invite on create" picker. Usernames aren't secret,
  // and the playgroup is small, so listing them is fine.
  const [others, setOthers] = useState<PublicUser[]>([]);
  const [invitees, setInvitees] = useState<string[]>([]);
  const [name, setName] = useState("");
  const [isPublic, setIsPublic] = useState(true);
  const [creating, setCreating] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const info = COLLECTION_TYPES.find((t) => t.key === type) ?? COLLECTION_TYPES[0];

  // Keyed on the id, not the session object, which the provider replaces on refresh.
  const myId = me.id;
  useEffect(() => {
    apiGetOptional<PublicUser[]>("/users", 0).then((us) =>
      setOthers((us ?? []).filter((u) => u.id !== myId)),
    );
  }, [myId]);

  // Candidates the search offers (everyone not already picked) and the picked users
  // themselves, resolved back to full records for the list below.
  const candidates = others.filter((u) => !invitees.includes(u.id));
  const selectedUsers = invitees
    .map((id) => others.find((u) => u.id === id))
    .filter((u): u is PublicUser => u != null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setCreating(true);
    try {
      // The cube starts empty; its Manage page is where you paste a list. Fire off the
      // chosen invites, then land on Manage so the owner can finish setup. Invitees
      // staged before switching to a type without invites aren't sent.
      const view = await createCube({ name: name.trim(), is_public: isPublic });
      const chosen = info.invites ? others.filter((u) => invitees.includes(u.id)) : [];
      await Promise.all(
        chosen.map((u) => apiPost(`/cubes/${view.cube.id}/invites`, { username: u.username })),
      );
      router.push(cubePath(view.cube.id, "/manage"));
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
      setCreating(false);
    }
  }

  return (
    <form onSubmit={submit} className="card">
      <label htmlFor="collectiontype">Type</label>
      <select
        id="collectiontype"
        value={type}
        onChange={(e) => setType(e.target.value as CollectionType)}
      >
        {COLLECTION_TYPES.map((t) => (
          <option key={t.key} value={t.key}>
            {t.label}
          </option>
        ))}
      </select>

      <label htmlFor="collectionname" style={{ marginTop: "0.75rem" }}>
        Name
      </label>
      <input
        id="collectionname"
        value={name}
        onChange={(e) => setName(e.target.value)}
        required
      />

      {info.invites && others.length > 0 && (
        <>
          <label style={{ marginTop: "0.75rem" }}>Invite members (optional)</label>
          <UserSearch
            users={candidates}
            onSelect={(u) => setInvitees((prev) => [...prev, u.id])}
            placeholder="Search users to invite…"
          />
          {selectedUsers.length > 0 && (
            <div style={{ marginTop: "0.5rem" }}>
              {selectedUsers.map((u) => (
                <MemberRow
                  key={u.id}
                  user={u}
                  onRemove={() => setInvitees((prev) => prev.filter((x) => x !== u.id))}
                />
              ))}
            </div>
          )}
          <p className="muted" style={{ margin: "0.35rem 0 0", fontSize: "0.8rem" }}>
            They&apos;ll get an invite to accept. You can add or remove members later from
            Manage cube.
          </p>
        </>
      )}

      <label style={{ marginTop: "0.75rem", display: "flex", alignItems: "center", gap: "0.4rem" }}>
        <input
          type="checkbox"
          style={{ width: "auto", margin: 0 }}
          checked={isPublic}
          onChange={(e) => setIsPublic(e.target.checked)}
        />
        Public
      </label>
      <p className="muted" style={{ margin: "0.2rem 0 0", fontSize: "0.8rem" }}>
        Anyone can view a public cube. A private one is visible to its members only.
      </p>

      {err && <p style={{ color: "var(--bad)", marginTop: "0.5rem" }}>{err}</p>}
      <button
        className="button"
        style={{ marginTop: "0.75rem" }}
        disabled={creating || name.trim() === ""}
      >
        {creating ? "Creating…" : `Create ${info.label.toLowerCase()}`}
      </button>
    </form>
  );
}
