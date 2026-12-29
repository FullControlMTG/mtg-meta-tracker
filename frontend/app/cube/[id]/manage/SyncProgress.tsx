import type { CSSProperties } from "react";
import type { CubeSyncStatus } from "@/lib/api";
import { cx } from "@/lib/cx";
import { Stack } from "@/components/layout";
import styles from "./manage.module.css";

export function isActive(s?: CubeSyncStatus): boolean {
  return s?.status === "queued" || s?.status === "resolving" || s?.status === "downloading";
}

// The state of the cube's last pool sync, under the settings form's buttons.
export function SyncProgress({ status }: { status?: CubeSyncStatus }) {
  if (!status || status.status === "none") return null;

  if (status.status === "failed") {
    return (
      <p className={cx(styles.note, styles.error)}>
        ✗ Sync failed{status.error ? `: ${status.error}` : ""}
      </p>
    );
  }
  if (status.status === "done") {
    const unresolved = status.unresolved ?? [];
    return (
      <Stack gap="xs" className={styles.note}>
        <p className={styles.good}>
          ✓ Synced {status.cards_total ?? 0} cards · {status.images_done ?? 0} images
          {status.images_failed ? ` · ${status.images_failed} failed` : ""}
        </p>
        {unresolved.length > 0 && (
          <p className={styles.error}>
            ⚠ {unresolved.length} name{unresolved.length === 1 ? "" : "s"} not found on Scryfall and
            not in the pool — check: {unresolved.join(", ")}
          </p>
        )}
      </Stack>
    );
  }
  const total = status.images_total ?? 0;
  const done = status.images_done ?? 0;
  const pct = total > 0 ? Math.round((done / total) * 100) : 0;
  const label =
    status.status === "downloading"
      ? `Downloading images ${done} / ${total}`
      : status.status === "resolving"
        ? "Resolving cards…"
        : "Queued…";
  return (
    <Stack gap="xs" className={styles.note}>
      <span className="muted">{label}</span>
      {status.status === "downloading" && total > 0 && (
        <div className={styles.progress}>
          <div
            className={styles.progressFill}
            style={{ "--pct": `${pct}%` } as CSSProperties}
          />
        </div>
      )}
    </Stack>
  );
}
