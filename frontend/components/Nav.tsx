"use client";

import Link from "next/link";
import { useSession } from "@/components/SessionProvider";
import { UserMenu } from "@/components/UserMenu";

// The global nav is chrome only — the site icon and the account menu. Admin lives in
// the account menu; cube navigation lives on the cube layout's tab bar, not here.
export function Nav() {
  const { me } = useSession();

  return (
    <nav className="nav">
      <div className="nav-row">
        {/* The brand is the site icon alone, no wordmark. /icon.png is the route Next
            serves app/icon.png from — the favicon — so the header and the tab can't
            drift apart. It's a link (prefetch + right-click "open in tab"), so the
            aria-label carries the name the image doesn't show. */}
        <Link href="/" className="nav-brand" aria-label="FullControlMTG Deckbuilder — home">
          <img className="nav-logo" src="/icon.png" alt="" width={28} height={28} />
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
          <UserMenu me={me} />
        )}
      </div>
    </nav>
  );
}
