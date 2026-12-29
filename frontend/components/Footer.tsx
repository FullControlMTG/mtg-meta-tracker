"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { Cluster } from "@/components/layout";
import styles from "./Footer.module.css";

const COPYRIGHT = "© 2026 FullControlMTG. Magic: The Gathering is © Wizards of the Coast.";

// Every page ends in the full footer, in normal flow (globals.css pushes it to the bottom
// of a short page). The marquee pages, the signed-out landing and the sign-in form, get
// the © line alone on a fixed translucent strip instead: they fit one screen, and a
// footer in the flow would make them scroll.
export function Footer() {
  const { me } = useSession();
  const pathname = usePathname();

  // Home doesn't know yet which page it is, the landing or the dashboard, and shows a
  // placeholder until it does; picking either footer here would flash the wrong one.
  if (pathname === "/" && me === undefined) return null;

  const overlay = (pathname === "/" && me === null) || pathname === "/login";
  if (overlay) {
    return (
      <footer className="site-footer site-footer--overlay">
        <p className="site-footer-copy">{COPYRIGHT}</p>
      </footer>
    );
  }

  return (
    <footer className="site-footer">
      <Cluster justify="between" className={styles.row}>
        <p className="site-footer-copy">{COPYRIGHT}</p>
        {/* Cluster passes no aria props, so the landmark wraps it. The links are
            tap-target: 44px on a touch screen without a taller footer. */}
        <nav aria-label="Footer">
          <Cluster gap="lg" className={styles.links}>
            <a
              href="https://fullcontrolmtg.com"
              target="_blank"
              rel="noopener noreferrer"
              className="tap-target"
            >
              FullControlMTG
            </a>
            <Link href="/explore" className="tap-target">
              Explore
            </Link>
            <a
              href="https://github.com/FullControlMTG/mtg-meta-tracker"
              target="_blank"
              rel="noopener noreferrer"
              className="tap-target"
            >
              GitHub
            </a>
          </Cluster>
        </nav>
      </Cluster>
    </footer>
  );
}
