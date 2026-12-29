"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { getInboxUnread, type PublicUser } from "@/lib/api";
import { useSignOut } from "@/components/SignOutButton";
import { Avatar } from "@/components/Avatar";
import { cx } from "@/lib/cx";
import styles from "./UserMenu.module.css";

// The account control in the top-right: a single name button that opens a dropdown.
// Everything about the signed-in user hangs off it, Admin included — the nav bar
// itself carries only the site icon.
export function UserMenu({ me }: { me: PublicUser }) {
  const [open, setOpen] = useState(false);
  const [unread, setUnread] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const pathname = usePathname();
  const signOut = useSignOut();

  // Close on a click outside or Escape; a menu that only the toggle can dismiss traps
  // the pointer.
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  // Navigating closes it — the same link that moved the page shouldn't leave the menu
  // hanging open over the new one.
  useEffect(() => setOpen(false), [pathname]);

  // Pending invites plus unread notifications, re-read on every navigation so reading
  // the inbox clears the badge. A failure — or the 501 stub before the inbox API ships
  // — reads as null and simply shows no badge.
  useEffect(() => {
    let live = true;
    getInboxUnread()
      .then((c) => live && setUnread(c ? c.invites + c.notifications : 0))
      .catch(() => live && setUnread(0));
    return () => {
      live = false;
    };
  }, [pathname, me.id]);

  const home = `/${encodeURIComponent(me.username)}`;

  return (
    <div className={styles.menu} ref={ref}>
      <button
        type="button"
        className={styles.button}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <Avatar avatar={me.avatar} size={24} />
        <span className={styles.name}>{me.display_name || me.username}</span>
        <span aria-hidden className={styles.caret}>
          ▾
        </span>
      </button>
      {open && (
        // user-menu-panel is a bare hook: the nav's hide-on-scroll rule in globals.css
        // keeps the bar pinned while it is open (:has(.user-menu-panel)).
        <div className={cx("user-menu-panel", styles.panel)} role="menu">
          <Link href="/decks/new" role="menuitem" className={styles.item}>
            Create deck
          </Link>
          <Link href="/collections/new" role="menuitem" className={styles.item}>
            Create collection
          </Link>
          <div className={styles.divider} role="separator" />
          <Link href={home} role="menuitem" className={styles.item}>
            Profile
          </Link>
          <Link href={`${home}/decks`} role="menuitem" className={styles.item}>
            My decks
          </Link>
          <Link href={`${home}/cubes`} role="menuitem" className={styles.item}>
            My cubes
          </Link>
          <Link href="/inbox" role="menuitem" className={styles.item}>
            Inbox
            {unread > 0 && (
              <span className="unread-badge" aria-label={`${unread} unread`}>
                {unread > 99 ? "99+" : unread}
              </span>
            )}
          </Link>
          <Link href="/settings" role="menuitem" className={styles.item}>
            Settings
          </Link>
          <div className={styles.divider} role="separator" />
          {me.role === "admin" && (
            <Link href="/admin" role="menuitem" className={styles.item}>
              Admin
            </Link>
          )}
          <button type="button" role="menuitem" className={styles.item} onClick={signOut}>
            Sign out
          </button>
        </div>
      )}
    </div>
  );
}
