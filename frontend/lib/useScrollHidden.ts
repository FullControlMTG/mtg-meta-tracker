"use client";

import { useEffect, useState } from "react";

// Deltas smaller than this are ignored: a trackpad's inertia tail and iOS's rubber band
// both emit one-pixel reversals, and without a dead zone the bar flickers at rest.
const JITTER_PX = 4;

// nextHidden is the hide-on-scroll rule, kept pure so it reads without the listener
// around it. Within the first `revealZone` pixels the bar always shows — hiding it
// there would leave a bar-shaped hole at the top of the page. Past it, scrolling down
// hides and scrolling up shows; a move inside the jitter band keeps the current state.
export function nextHidden(
  prevY: number,
  y: number,
  hidden: boolean,
  revealZone: number,
): boolean {
  if (y <= revealZone) return false;
  const delta = y - prevY;
  if (Math.abs(delta) < JITTER_PX) return hidden;
  return delta > 0;
}

// useScrollHidden reports whether a scroll-away header should currently be hidden.
// It always tracks the window, at every width; the caller's CSS decides at which widths
// the flag actually moves anything (the 640px block, for the nav).
export function useScrollHidden(revealZone: number): boolean {
  const [hidden, setHidden] = useState(false);

  useEffect(() => {
    let prevY = window.scrollY;
    let current = false;
    const onScroll = () => {
      const y = window.scrollY;
      const next = nextHidden(prevY, y, current, revealZone);
      // Only a move that cleared the jitter band becomes the new baseline, so a slow
      // drag of many tiny steps still adds up to a direction.
      if (y <= revealZone || Math.abs(y - prevY) >= JITTER_PX) prevY = y;
      if (next !== current) {
        current = next;
        setHidden(next);
      }
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, [revealZone]);

  return hidden;
}
