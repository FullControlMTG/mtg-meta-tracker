"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { setDecklistVisibility } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { ConflictNotice } from "@/components/ConflictNotice";
import { Stack } from "@/components/layout";
import styles from "./DeckPrivacyToggle.module.css";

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
    // One item in the deck page's action bar; the notice stays under the switch.
    <Stack gap="xs">
      <label className={styles.toggle}>
        <input
          type="checkbox"
          className={styles.checkbox}
          checked={value}
          disabled={busy}
          onChange={(e) => void change(e.target.checked)}
        />
        Public
        <span className={`muted ${styles.hint}`}>
          {value ? "— anyone can view this deck" : "— only you and its cubes' members"}
        </span>
      </label>
      <ConflictNotice error={error} />
    </Stack>
  );
}
