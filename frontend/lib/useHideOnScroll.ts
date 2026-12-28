"use client";

import { useEffect, useState } from "react";

// True while the window is scrolling down past `offset` pixels; false near the top and
// on any scroll up. Within the first `offset` pixels it never hides, so a short nudge
// from the top doesn't make the bar flicker away and leave a hole where it sat.
export function useHideOnScroll(offset: number): boolean {
  const [hidden, setHidden] = useState(false);

  useEffect(() => {
    let last = window.scrollY;
    const onScroll = () => {
      // Clamped to the page's real scroll range: iOS rubber-banding reports a scrollY
      // past the end even on a page that fits the screen (the landing, /login), and an
      // overscroll bounce must not count as scrolling down.
      const max = document.documentElement.scrollHeight - window.innerHeight;
      const y = Math.min(window.scrollY, max);
      if (y <= offset) setHidden(false);
      else if (y !== last) setHidden(y > last);
      last = y;
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, [offset]);

  return hidden;
}
