"use client";

import { useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { UserMenu } from "@/components/UserMenu";
import { useScrollHidden } from "@/lib/useScrollHidden";

// The bar's height, in step with `--nav-h` in globals.css. On a phone the bar only
// starts hiding once the page has scrolled past it.
const NAV_H = 44;

// The global nav is chrome only — the site icon and the account menu. Admin lives in
// the account menu; cube navigation lives on the cube layout's tab bar, not here.
export function Nav() {
  const { me } = useSession();
  const pathname = usePathname();
  const scrolledAway = useScrollHidden(NAV_H);
  const [menuOpen, setMenuOpen] = useState(false);

  // Over the marquee (the signed-out landing) and on /explore the bar goes translucent
  // and stops taking up room; those pages leave `--nav-h` clear where it matters. The
  // landing waits for the session to read signed out, so a member's dashboard never
  // flashes under a see-through bar.
  const overlay = pathname === "/explore" || (pathname === "/" && me === null);
  // An open account menu pins the bar: hiding it would carry the dropdown off-screen
  // with it. Gated on `me` too: signing out unmounts the menu without closing it.
  const hidden = scrolledAway && !(menuOpen && me);
  const className = ["nav", overlay && "nav--overlay", hidden && "nav--hidden"]
    .filter(Boolean)
    .join(" ");

  return (
    <nav className={className}>
      <div className="nav-row">
        {/* The brand is the site icon alone, no wordmark. /icon.png is the route Next
            serves app/icon.png from — the favicon — so the header and the tab can't
            drift apart. It's a link (prefetch + right-click "open in tab"), so the
            aria-label carries the name the image doesn't show. */}
        <Link href="/" className="nav-brand" aria-label="FullControlMTG Deckbuilder — home">
          <img className="nav-logo" src="/icon.png" alt="" width={24} height={24} />
        </Link>
        <span className="nav-spacer" />
        {me === undefined ? (
          <span className="nav-link" style={{ opacity: 0.5 }}>
            …
          </span>
        ) : me === null ? (
          <Link href="/login" className="nav-link">
            Sign in
          </Link>
        ) : (
          <UserMenu me={me} onOpenChange={setMenuOpen} />
        )}
      </div>
    </nav>
  );
}
