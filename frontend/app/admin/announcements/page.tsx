"use client";

import { useEffect, useState } from "react";
import {
  deleteAnnouncement,
  listAdminAnnouncements,
  reorderAnnouncements,
  updateAnnouncement,
  type Announcement,
} from "@/lib/api";
import { AnnouncementAdminList } from "@/components/AnnouncementAdminList";
import { AnnouncementEditor } from "@/components/AnnouncementEditor";
import { Modal } from "@/components/Modal";
import { Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

const errMsg = (e: unknown) => String(e instanceof Error ? e.message : e);

// The site's announcement banners: create, edit, toggle, reorder, delete. Access is
// gated by app/admin/layout.tsx. A failed request keeps the list as it was and says so
// inline; only a reorder is applied before the server answers, so only it reverts.
export default function AnnouncementsPage() {
  const [items, setItems] = useState<Announcement[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // null: closed; "new": creating; an announcement: editing it.
  const [editing, setEditing] = useState<Announcement | "new" | null>(null);

  function refresh() {
    listAdminAnnouncements()
      .then((list) => setItems(list ?? []))
      .catch((e) => {
        setErr(errMsg(e));
        setItems((cur) => cur ?? []);
      });
  }
  useEffect(refresh, []);

  async function run(fn: () => Promise<void>) {
    setBusy(true);
    setErr(null);
    try {
      await fn();
    } catch (e) {
      setErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  }

  const replace = (a: Announcement) =>
    setItems((cur) => cur && cur.map((x) => (x.id === a.id ? a : x)));

  function reorder(next: Announcement[]) {
    const prev = items;
    setItems(next);
    run(async () => {
      try {
        setItems(await reorderAnnouncements(next.map((a) => a.id)));
      } catch (e) {
        setItems(prev);
        throw e;
      }
    });
  }

  const toggle = (a: Announcement) =>
    run(async () => replace(await updateAnnouncement(a.id, { enabled: !a.enabled })));

  function remove(a: Announcement) {
    if (!window.confirm("Delete this announcement? This cannot be undone.")) return;
    run(async () => {
      await deleteAnnouncement(a.id);
      // The server re-densifies positions, so take its list rather than splice ours.
      setItems(await listAdminAnnouncements());
    });
  }

  function saved(a: Announcement) {
    setEditing(null);
    setErr(null);
    setItems((cur) => {
      if (!cur) return [a];
      return cur.some((x) => x.id === a.id)
        ? cur.map((x) => (x.id === a.id ? a : x))
        : [...cur, a];
    });
  }

  return (
    <Stack as="main" className={cx("container", styles.page)} gap="lg">
      <Stack gap="sm">
        <h1>Announcements</h1>
        <p className={cx("muted", styles.intro)}>
          Banners at the top of the pages they target, in this order. New ones start off.
        </p>
      </Stack>

      <Stack gap="sm">
        <div className="section-head">
          <h2 className="section-title">Banners</h2>
          <button type="button" className="ghost-button" onClick={() => setEditing("new")}>
            New announcement
          </button>
        </div>

        {err && <p className={styles.error}>{err}</p>}

        <div className="card">
          {items === null ? (
            <p className={cx("muted", styles.status)}>Loading…</p>
          ) : items.length === 0 ? (
            <p className={cx("empty-prompt", styles.status)}>No announcements yet.</p>
          ) : (
            <AnnouncementAdminList
              items={items}
              busy={busy}
              onReorder={reorder}
              onToggle={toggle}
              onEdit={setEditing}
              onDelete={remove}
            />
          )}
        </div>
      </Stack>

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing === "new" ? "New announcement" : "Edit announcement"}
      >
        {editing !== null && (
          <AnnouncementEditor
            // A fresh editor per target, so switching rows never carries a draft over.
            key={editing === "new" ? "new" : editing.id}
            initial={editing === "new" ? undefined : editing}
            onSaved={saved}
            onCancel={() => setEditing(null)}
          />
        )}
      </Modal>
    </Stack>
  );
}
