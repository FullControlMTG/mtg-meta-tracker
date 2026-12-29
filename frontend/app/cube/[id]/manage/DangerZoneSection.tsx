"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { apiDelete } from "@/lib/api";
import { cx } from "@/lib/cx";
import { Cluster, Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import styles from "./manage.module.css";

// Deleting a cube cascades to its pool, decks, combos, members, and invites, so it asks
// the owner to type the cube's name — the same friction GitHub uses for an irreversible,
// far-reaching delete.
export function DangerZoneSection({ cubeId, cubeName }: { cubeId: string; cubeName: string }) {
  const router = useRouter();
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const armed = confirm.trim() === cubeName;

  async function del() {
    if (!armed) return;
    setBusy(true);
    setErr(null);
    try {
      await apiDelete(`/cubes/${cubeId}`);
      router.push("/");
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
      setBusy(false);
    }
  }

  return (
    <Section title="Danger zone">
      <Stack className={cx("card", styles.danger)}>
        <p className={cx("muted", styles.note)}>
          Deleting removes the cube, its card pool, every deck in it, its combos, and its
          member list — permanently. This cannot be undone.
        </p>
        <Field
          label={
            <>
              Type <strong className={styles.wrap}>{cubeName}</strong> to confirm
            </>
          }
          htmlFor="confirm-name"
          error={err}
        >
          <input
            id="confirm-name"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="off"
          />
        </Field>
        <Cluster>
          <button
            type="button"
            className={cx("button", armed ? styles.deleteArmed : styles.deleteIdle)}
            onClick={del}
            disabled={!armed || busy}
          >
            {busy ? "Deleting…" : "Delete cube"}
          </button>
        </Cluster>
      </Stack>
    </Section>
  );
}
