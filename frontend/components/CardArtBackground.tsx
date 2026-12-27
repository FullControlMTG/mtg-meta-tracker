"use client";

import { useState, type CSSProperties } from "react";
import { cardArtUrl } from "@/lib/api";

// The F4 tile art: 1 card fills the tile; 2 or 3 sit side by side, split by "/"
// diagonals about 20° off vertical, with a soft fade across each seam.
//
// Geometry is in container units (the root is a size container), so the seam keeps
// its angle whatever the tile's aspect ratio: a seam leans tan(20°)·H = 36.4cqh
// across the tile's height, i.e. ±18.2cqh about its midpoint. Each panel is
// clip-pathed to its band, widened by SEAM_W past every inner seam, and every panel
// after the first carries a mask that fades in across that overlap. The mask is a
// 110deg gradient — perpendicular to a 20° seam — and seamPos() is where the seam
// falls along that gradient's line.
const HALF_LEAN = "18.2cqh";
const SEAM_W = "3cqw"; // horizontal overlap on each side of a seam
const FADE_W = "2.82cqw"; // the same overlap measured across the seam (× cos 20°)

// Where a seam at fraction f of the width sits on a 110deg gradient line over a
// W×H box: f·W·sin110° + H·|cos110°|/2.
const seamPos = (f: number) => `(${(f * 93.97).toFixed(2)}cqw + 17.1cqh)`;

const pct = (f: number) => `${(f * 100).toFixed(4)}%`;

function panelStyle(i: number, n: number): CSSProperties {
  if (n === 1) return {};
  const lo = i / n;
  const hi = (i + 1) / n;
  const leftTop = i === 0 ? "0%" : `calc(${pct(lo)} + ${HALF_LEAN} - ${SEAM_W})`;
  const leftBot = i === 0 ? "0%" : `calc(${pct(lo)} - ${HALF_LEAN} - ${SEAM_W})`;
  const rightTop = i === n - 1 ? "100%" : `calc(${pct(hi)} + ${HALF_LEAN} + ${SEAM_W})`;
  const rightBot = i === n - 1 ? "100%" : `calc(${pct(hi)} - ${HALF_LEAN} + ${SEAM_W})`;
  const style: CSSProperties = {
    clipPath: `polygon(${leftTop} 0, ${rightTop} 0, ${rightBot} 100%, ${leftBot} 100%)`,
  };
  if (i > 0) {
    const mask =
      `linear-gradient(110deg, transparent calc(${seamPos(lo)} - ${FADE_W}), ` +
      `#000 calc(${seamPos(lo)} + ${FADE_W}))`;
    style.maskImage = mask;
    style.WebkitMaskImage = mask;
  }
  return style;
}

// The art box spans the panel's whole slanted band, so object-fit centres each art in
// its own panel rather than on the tile. Left and width, not left and right: an
// absolutely positioned <img> with width auto takes its intrinsic width and ignores
// `right`.
function artStyle(i: number, n: number): CSSProperties {
  if (n === 1) return { left: 0, width: "100%" };
  const pad = `(${HALF_LEAN} + ${SEAM_W})`;
  const lo = i === 0 ? "0%" : `(${pct(i / n)} - ${pad})`;
  const hi = i === n - 1 ? "100%" : `(${pct((i + 1) / n)} + ${pad})`;
  return { left: `calc(${lo})`, width: `calc(${hi} - ${lo})` };
}

// Absolutely positioned; fills its parent, which must be `position: relative` and put
// its own content above this (z-index 1). Text on it uses --on-marquee: the scrim is
// dark in both schemes.
export function CardArtBackground({ cardIds }: { cardIds: string[] }) {
  // A failed image drops out and the rest re-split the tile, rather than leaving a
  // hole. Keyed by id, so the surviving panels keep their loaded images.
  const [failed, setFailed] = useState<ReadonlySet<string>>(new Set());
  const ids = Array.from(new Set(cardIds)).slice(0, 3);
  if (ids.length === 0) return null;
  const shown = ids.filter((id) => !failed.has(id));
  const fail = (id: string) =>
    setFailed((prev) => (prev.has(id) ? prev : new Set(prev).add(id)));

  return (
    <div className="card-art" aria-hidden>
      {shown.map((id, i) => (
        <div key={id} className="card-art-panel" style={panelStyle(i, shown.length)}>
          <img
            src={cardArtUrl(id)}
            alt=""
            className="card-art-img"
            style={artStyle(i, shown.length)}
            loading="lazy"
            decoding="async"
            draggable={false}
            onError={() => fail(id)}
            // A server-rendered <img> can fail before hydration attaches onError, and
            // that error is never replayed; a complete image with no pixels is one.
            ref={(img) => {
              if (img?.complete && img.naturalWidth === 0) fail(id);
            }}
          />
        </div>
      ))}
      {/* Kept even if every image failed: the tile's text is already light. */}
      <div className="card-art-scrim" />
    </div>
  );
}
