"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { apiGetOptional, apiPost, createCube, type PublicUser } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { COLLECTION_TYPES, type CollectionType } from "@/lib/collections";
import { InviteePicker } from "@/components/InviteePicker";
import { Field, Stack } from "@/components/layout";
import styles from "./CollectionForm.module.css";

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
  // Everyone but the caller, for the Members picker. Usernames aren't secret, and the
  // playgroup is small, so listing them is fine.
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
      <Stack>
        <Field label="Type" htmlFor="collectiontype" hint={info.description}>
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
        </Field>

        <Field label="Name" htmlFor="collectionname">
          <input
            id="collectionname"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
        </Field>

        <label
          className="form-check"
          title={`Anyone, signed out included, can view a public ${info.label.toLowerCase()}.`}
        >
          <input
            type="checkbox"
            checked={isPublic}
            onChange={(e) => setIsPublic(e.target.checked)}
          />
          Public
        </label>

        {/* Not a Field: the picker is a search box and a chip list, with no single
            control for a label to point at. */}
        {info.invites && others.length > 0 && (
          <Stack gap="xs">
            <span className={styles.label}>Members</span>
            <InviteePicker users={others} selected={invitees} onChange={setInvitees} />
          </Stack>
        )}

        {err && <p className={styles.error}>{err}</p>}
        <div>
          <button className="button" disabled={creating || name.trim() === ""}>
            {creating ? "Creating…" : `Create ${info.label.toLowerCase()}`}
          </button>
        </div>
      </Stack>
    </form>
  );
}
