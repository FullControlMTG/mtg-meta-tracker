"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { setDecklistVisibility } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { ConflictNotice } from "@/components/ConflictNotice";

// The owner's public/private switch on a deck page. A change that would break a
// privacy rule comes back as a 409 privacy_conflict; the switch stays where it was and
// the notice says what to fix first, because the server never half-applies it.
export function DeckPrivacyToggle({
  deckId,
  ownerId,
  isPublic,
}: {
  deckId: string;
  ownerId: string;
  isPublic: boolean;
}) {
  const { me } = useSession();
  const router = useRouter();
  const [value, setValue] = useState(isPublic);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);

  // A router.refresh() re-renders the page with the saved flag; follow it.
  useEffect(() => setValue(isPublic), [isPublic]);

  if (!me || (me.id !== ownerId && me.role !== "admin")) return null;

  async function change(next: boolean) {
    setBusy(true);
    setError(null);
    try {
      const saved = await setDecklistVisibility(deckId, next);
      setValue(saved.decklist.is_public);
      router.refresh();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div style={{ margin: "0.5rem 0" }}>
      <label style={{ display: "inline-flex", alignItems: "center", gap: "0.4rem" }}>
        <input
          type="checkbox"
          style={{ width: "auto" }}
          checked={value}
          disabled={busy}
          onChange={(e) => void change(e.target.checked)}
        />
        Public
        <span className="muted" style={{ fontSize: "0.85rem" }}>
          {value ? "— anyone can view this deck" : "— only you and its cubes' members"}
        </span>
      </label>
      <ConflictNotice error={error} />
    </div>
  );
}
