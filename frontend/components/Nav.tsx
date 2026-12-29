"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { UserMenu } from "@/components/UserMenu";
import { useHideOnScroll } from "@/lib/useHideOnScroll";
import { cx } from "@/lib/cx";
import styles from "./Nav.module.css";

// The bar's height in pixels; keep it equal to --nav-h in globals.css. The bar only
// hides once the page has scrolled past its own height.
const NAV_H = 44;

// The global nav is chrome only — the site icon, Explore, and the account menu. Admin
// lives in the account menu; cube navigation lives on the cube layout's tab bar.
export function Nav() {
  const { me } = useSession();
  const pathname = usePathname();
  // The pages whose own art should run under the bar: the marquee landing and explore.
  // The signed-in "/" is the dashboard, which gets the ordinary bar.
  const overlay = pathname === "/explore" || (pathname === "/" && me === null);
  // Only the phone layout acts on nav--hidden; see the 640px block in globals.css.
  const hidden = useHideOnScroll(NAV_H);
  const className = cx("nav", overlay && "nav--overlay", hidden && "nav--hidden");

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
        {/* For everyone, signed in or out: Explore is the public showcase. The links
            are tap-target so a touch screen gets 44px without a taller bar. */}
        <Link
          href="/explore"
          className="nav-link tap-target"
          aria-current={pathname === "/explore" ? "page" : undefined}
        >
          Explore
        </Link>
        {me === undefined ? (
          <span className={cx("nav-link", styles.pending)}>…</span>
        ) : me === null ? (
          <Link href="/login" className="nav-link tap-target">
            Sign in
          </Link>
        ) : (
          <UserMenu me={me} />
        )}
      </div>
    </nav>
  );
}
