"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { getInboxUnread, type PublicUser } from "@/lib/api";
import { useSignOut } from "@/components/SignOutButton";

// The account control in the top-right: a single name button that opens a dropdown.
// Everything about the signed-in user hangs off it, Admin included — the nav bar
// itself carries only the site icon.
export function UserMenu({
  me,
  onOpenChange,
}: {
  me: PublicUser;
  // Lets the nav stay pinned on a phone while the dropdown hangs off it.
  onOpenChange?: (open: boolean) => void;
}) {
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

  useEffect(() => onOpenChange?.(open), [open, onOpenChange]);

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
    <div className="user-menu" ref={ref}>
      <button
        type="button"
        className="user-menu-button"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {me.display_name || me.username}
        <span aria-hidden className="user-menu-caret">
          ▾
        </span>
      </button>
      {open && (
        <div className="user-menu-panel" role="menu">
          <Link href="/decks/new" role="menuitem" className="user-menu-item">
            Create deck
          </Link>
          <Link href="/collections/new" role="menuitem" className="user-menu-item">
            Create collection
          </Link>
          <div className="user-menu-divider" role="separator" />
          <Link href={home} role="menuitem" className="user-menu-item">
            Profile
          </Link>
          <Link href={`${home}/decks`} role="menuitem" className="user-menu-item">
            My decks
          </Link>
          <Link href={`${home}/cubes`} role="menuitem" className="user-menu-item">
            My cubes
          </Link>
          <Link href="/inbox" role="menuitem" className="user-menu-item user-menu-item-row">
            Inbox
            {unread > 0 && (
              <span className="unread-badge" aria-label={`${unread} unread`}>
                {unread > 99 ? "99+" : unread}
              </span>
            )}
          </Link>
          <Link href="/settings" role="menuitem" className="user-menu-item">
            Settings
          </Link>
          <div className="user-menu-divider" role="separator" />
          {me.role === "admin" && (
            <Link href="/admin" role="menuitem" className="user-menu-item">
              Admin
            </Link>
          )}
          <button type="button" role="menuitem" className="user-menu-item" onClick={signOut}>
            Sign out
          </button>
        </div>
      )}
    </div>
  );
}
