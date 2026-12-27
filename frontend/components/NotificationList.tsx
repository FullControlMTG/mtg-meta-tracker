"use client";

import { useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import {
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type Notification,
} from "@/lib/api";

// relativeTime renders an ISO timestamp as "5 minutes ago", "3 days ago". Client-only
// (this list never server-renders), so the viewer's clock and locale are fine to use.
const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 365 * 24 * 3600],
  ["month", 30 * 24 * 3600],
  ["week", 7 * 24 * 3600],
  ["day", 24 * 3600],
  ["hour", 3600],
  ["minute", 60],
];
const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });
function relativeTime(iso: string, now = Date.now()): string {
  const secs = (new Date(iso).getTime() - now) / 1000;
  if (Number.isNaN(secs)) return "";
  for (const [unit, size] of UNITS) {
    if (Math.abs(secs) >= size) return rtf.format(Math.round(secs / size), unit);
  }
  return "just now";
}

// Only follow app-relative links: "/decks/x" yes, "//evil.example" or "https://…" no.
function appLink(link: string | null | undefined): string | null {
  return link && link.startsWith("/") && !link.startsWith("//") ? link : null;
}

// The caller's notifications, newest first, with per-item and bulk mark-read. Read state
// is updated locally after the server accepts it, so nothing reloads. A null from the
// API (unreachable, or the 501 stub) renders as the empty state, never a crash.
// `heading` goes in a .section-head above the card, with "Mark all read" beside it: the
// bulk action is the section's, so it sits on the section's line, not over one row.
export function NotificationList({ heading }: { heading: ReactNode }) {
  const [items, setItems] = useState<Notification[] | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    listNotifications().then((n) => {
      if (!live) return;
      const list = [...(n ?? [])];
      list.sort((a, b) => b.created_at.localeCompare(a.created_at));
      setItems(list);
    });
    return () => {
      live = false;
    };
  }, []);

  function setRead(ids: Set<string> | "all") {
    const at = new Date().toISOString();
    setItems((cur) =>
      cur?.map((n) => (!n.read_at && (ids === "all" || ids.has(n.id)) ? { ...n, read_at: at } : n)) ?? cur,
    );
  }

  async function markRead(n: Notification) {
    if (n.read_at) return;
    setErr(null);
    try {
      await markNotificationRead(n.id);
      setRead(new Set([n.id]));
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  async function markAll() {
    setErr(null);
    try {
      await markAllNotificationsRead();
      setRead("all");
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  const unread = items?.some((n) => !n.read_at) ?? false;

  return (
    <>
      <div className="section-head">
        {heading}
        {unread && (
          <button type="button" className="ghost-button" onClick={markAll}>
            Mark all read
          </button>
        )}
      </div>
      <div className="card">
        {err && <p style={{ color: "var(--bad)" }}>{err}</p>}
        {items === null ? (
          <p className="muted">Loading…</p>
        ) : items.length === 0 ? (
          <p className="empty-prompt">No messages.</p>
        ) : (
          <NotificationRows items={items} onRead={markRead} />
        )}
      </div>
    </>
  );
}

function NotificationRows({
  items,
  onRead,
}: {
  items: Notification[];
  onRead: (n: Notification) => Promise<void>;
}) {
  return (
    <ul className="row-list">
      {items.map((n) => {
        const isUnread = !n.read_at;
        const href = appLink(n.link);
        return (
          <li
            key={n.id}
            data-unread={isUnread || undefined}
            onClick={() => void onRead(n)}
            style={{
              padding: "0 0.6rem",
              borderLeft: `3px solid ${isUnread ? "var(--accent)" : "transparent"}`,
              borderBottom: "1px solid var(--border)",
              background: isUnread ? "var(--accent-weak)" : undefined,
              cursor: isUnread ? "pointer" : undefined,
            }}
          >
            <div className="row" style={{ borderBottom: "none" }}>
              <div
                className="row-title"
                title={n.title}
                style={{ fontWeight: isUnread ? 600 : 400 }}
              >
                {href ? <Link href={href}>{n.title}</Link> : n.title}
              </div>
              {isUnread && (
                <span className="row-meta">
                  {/* Icon-only on a phone, where the label squeezed the title. */}
                  <button
                    type="button"
                    className="ghost-button mark-read"
                    aria-label="Mark read"
                    title="Mark read"
                    onClick={(e) => {
                      e.stopPropagation();
                      void onRead(n);
                    }}
                  >
                    <span className="hide-mobile">Mark read</span>
                    <span className="show-mobile" aria-hidden="true">
                      ✓
                    </span>
                  </button>
                </span>
              )}
              <time
                className="row-aside"
                dateTime={n.created_at}
                title={new Date(n.created_at).toLocaleString()}
              >
                {relativeTime(n.created_at)}
              </time>
            </div>
            {/* The body is the message itself, and a notification may have no page
                to read it on, so it gets a full-width second line that wraps rather
                than an ellipsis. Only the line above is held to one line. */}
            {n.body && (
              <div
                className="muted"
                style={{
                  fontSize: "0.85rem",
                  marginTop: "-0.15rem",
                  paddingBottom: "0.35rem",
                }}
              >
                {n.body}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
