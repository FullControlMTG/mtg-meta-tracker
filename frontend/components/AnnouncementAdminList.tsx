"use client";

import { useState } from "react";
import type { Announcement } from "@/lib/api";
import { audiencesSummary, locationsSummary } from "@/lib/announcements";
import { AnnouncementBanner } from "@/components/AnnouncementBanner";
import { Cluster } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./AnnouncementAdminList.module.css";

// moveTo returns list with the item at `from` placed before what is now at index `to`
// (0..length; length means the end). Both a drop and the ↑/↓ buttons go through it.
function moveTo<T>(list: T[], from: number, to: number): T[] {
  const next = list.slice();
  const [item] = next.splice(from, 1);
  next.splice(to > from ? to - 1 : to, 0, item);
  return next;
}

// Every banner in display order, each row showing the banner itself as its preview.
// Reordering is native HTML5 drag and drop, plus ↑/↓ buttons because drag and drop
// does nothing on touch screens or from a keyboard. The list owns only the drag state;
// the page owns the data and the requests.
export function AnnouncementAdminList({
  items,
  busy,
  onReorder,
  onToggle,
  onEdit,
  onDelete,
}: {
  items: Announcement[];
  // A request is in flight. Reordering, toggling and deleting are held off: each reply
  // replaces list state, and the first to finish would clear busy under the others.
  busy: boolean;
  onReorder: (next: Announcement[]) => void;
  onToggle: (a: Announcement) => void;
  onEdit: (a: Announcement) => void;
  onDelete: (a: Announcement) => void;
}) {
  const [dragFrom, setDragFrom] = useState<number | null>(null);
  // The insertion point under the pointer, as an index into items (0..length).
  const [dropAt, setDropAt] = useState<number | null>(null);

  function move(from: number, to: number) {
    const next = moveTo(items, from, to);
    if (next.some((a, i) => a.id !== items[i].id)) onReorder(next);
  }

  function endDrag() {
    setDragFrom(null);
    setDropAt(null);
  }

  return (
    <ul className="row-list">
      {items.map((a, i) => {
        // A drop that would leave the item where it is shows no indicator.
        const showDrop =
          dragFrom !== null && dropAt !== null && dropAt !== dragFrom && dropAt !== dragFrom + 1;
        const indicator = !showDrop
          ? undefined
          : dropAt === i
            ? styles.dropBefore
            : dropAt === items.length && i === items.length - 1
              ? styles.dropAfter
              : undefined;
        return (
          <li
            key={a.id}
            className={cx(
              styles.row,
              !a.enabled && styles.off,
              dragFrom === i && styles.dragging,
              indicator,
            )}
            draggable={!busy}
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = "move";
              // Firefox starts no drag without data.
              e.dataTransfer.setData("text/plain", a.id);
              setDragFrom(i);
            }}
            onDragOver={(e) => {
              if (dragFrom === null) return;
              e.preventDefault();
              e.dataTransfer.dropEffect = "move";
              const box = e.currentTarget.getBoundingClientRect();
              setDropAt(e.clientY < box.top + box.height / 2 ? i : i + 1);
            }}
            onDrop={(e) => {
              e.preventDefault();
              if (dragFrom !== null && dropAt !== null) move(dragFrom, dropAt);
              endDrag();
            }}
            onDragEnd={endDrag}
          >
            <span className={styles.handle} aria-hidden="true" title="Drag to reorder">
              ⋮⋮
            </span>
            <div className={styles.preview}>
              <AnnouncementBanner preview announcement={a} />
            </div>
            <Cluster as="span" gap="xs" justify="end" className={styles.controls}>
              <AudienceAndLocations a={a} />
              <button
                type="button"
                className={cx("ghost-button", styles.tight, a.enabled && "active")}
                aria-pressed={a.enabled}
                aria-label={a.enabled ? "Enabled; turn off" : "Disabled; turn on"}
                disabled={busy}
                onClick={() => onToggle(a)}
              >
                {a.enabled ? "On" : "Off"}
              </button>
              <button
                type="button"
                className={cx("ghost-button", styles.tight, styles.move)}
                aria-label="Move up"
                disabled={busy || i === 0}
                onClick={() => move(i, i - 1)}
              >
                ↑
              </button>
              <button
                type="button"
                className={cx("ghost-button", styles.tight, styles.move)}
                aria-label="Move down"
                disabled={busy || i === items.length - 1}
                onClick={() => move(i, i + 2)}
              >
                ↓
              </button>
              <button
                type="button"
                className={cx("ghost-button", styles.tight)}
                onClick={() => onEdit(a)}
              >
                Edit
              </button>
              <button
                type="button"
                className={cx("ghost-button", styles.tight, styles.danger)}
                disabled={busy}
                onClick={() => onDelete(a)}
              >
                Delete
              </button>
            </Cluster>
          </li>
        );
      })}
    </ul>
  );
}

// "Everyone · Cube pages, Deck pages": who, then where. The pill truncates long lists,
// so the full text is in its title.
function AudienceAndLocations({ a }: { a: Announcement }) {
  const text = `${audiencesSummary(a.audiences)} · ${locationsSummary(a.locations)}`;
  return (
    <span className={cx("pill", styles.target)} title={text}>
      {text}
    </span>
  );
}
