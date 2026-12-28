"use client";

import { useState } from "react";
import { updateProfile, type PublicUser } from "@/lib/api";
import { AVATARS, type AvatarGroup } from "@/lib/avatars";
import { useSession } from "@/components/SessionProvider";
import { Avatar } from "@/components/Avatar";
import { ConflictNotice } from "@/components/ConflictNotice";

// "" is the default avatar: not a key, but what the backend stores as NULL, and what
// avatarSrc() renders as the silhouette.
const DEFAULT_KEY = "";

const GROUPS: { group: AvatarGroup; title: string }[] = [
  { group: "planeswalker", title: "Planeswalkers" },
  { group: "legend", title: "Legends" },
  { group: "kindred", title: "Kindred" },
  { group: "mana", title: "Mana" },
];

// The stored key, or the default when it's unset or one this frontend doesn't know.
function currentKey(me: PublicUser): string {
  const key = me.avatar ?? DEFAULT_KEY;
  return AVATARS.some((a) => a.key === key) ? key : DEFAULT_KEY;
}

// The /settings avatar section. A click saves at once: the tile highlights
// optimistically, and reverts if PUT /me/profile fails.
export function AvatarPicker({ me }: { me: PublicUser }) {
  const { refresh } = useSession();
  const [selected, setSelected] = useState(() => currentKey(me));
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function choose(key: string) {
    if (busy || key === selected) return;
    const previous = selected;
    setSelected(key);
    setError(null);
    setBusy(true);
    try {
      await updateProfile({ avatar: key });
    } catch (e) {
      setSelected(previous);
      setError(e);
      setBusy(false);
      return;
    }
    // The save stuck; the refresh only brings the nav (and other tabs) up to date, so
    // a failure here mustn't revert the highlight.
    await refresh().catch(() => {});
    setBusy(false);
  }

  const tile = (key: string, label: string) => (
    <button
      key={key || "default"}
      type="button"
      className="avatar-tile"
      aria-pressed={selected === key}
      disabled={busy}
      onClick={() => choose(key)}
    >
      <Avatar avatar={key} size={64} />
      <span title={label}>{label}</span>
    </button>
  );

  return (
    <section className="card" aria-busy={busy}>
      <h2 style={{ marginTop: 0 }}>Avatar</h2>
      <h3 className="avatar-group-title">Default</h3>
      <div className="avatar-grid">{tile(DEFAULT_KEY, "Default")}</div>
      {GROUPS.map(({ group, title }) => (
        <div key={group}>
          <h3 className="avatar-group-title">{title}</h3>
          <div className="avatar-grid">
            {AVATARS.filter((a) => a.group === group).map((a) => tile(a.key, a.label))}
          </div>
        </div>
      ))}
      <ConflictNotice error={error} />
    </section>
  );
}
