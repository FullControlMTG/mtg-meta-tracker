"use client";

import { useEffect, useState, type ReactNode } from "react";
import { CARD_PREVIEW_H, CARD_PREVIEW_W, CardPreview } from "@/components/CardPreview";
import { canHover, placeFloating, type Placed } from "@/lib/hover";

// A `[[Card Name]]` reference in deck text: a link out to Scryfall and, for a resolved
// card on a pointer device, the card's image while hovered or focused. Built by
// Markdown from the nodes lib/markdown/cardRefs.ts makes; nothing else renders one.
export function CardRefLink({
  href,
  cardId,
  children,
}: {
  href?: string;
  // Absent for an unresolved reference, which has no image to show.
  cardId?: string;
  children: ReactNode;
}) {
  const [hoverable, setHoverable] = useState(false);
  useEffect(() => setHoverable(canHover()), []);
  const [at, setAt] = useState<Placed | null>(null);

  const show = (x: number, y: number) =>
    setAt(placeFloating(x, y, CARD_PREVIEW_W, CARD_PREVIEW_H));
  const hover =
    hoverable && cardId
      ? {
          onMouseEnter: (e: React.MouseEvent) => show(e.clientX, e.clientY),
          onMouseMove: (e: React.MouseEvent) => show(e.clientX, e.clientY),
          onMouseLeave: () => setAt(null),
          onFocus: (e: React.FocusEvent<HTMLAnchorElement>) => {
            const r = e.currentTarget.getBoundingClientRect();
            show(r.right, r.top + r.height / 2);
          },
          onBlur: () => setAt(null),
        }
      : {};

  return (
    <>
      <a href={href} target="_blank" rel="noopener noreferrer nofollow ugc" {...hover}>
        {children}
      </a>
      {at && cardId && (
        <CardPreview src={`/api/cards/${cardId}/image?v=normal`} {...at} />
      )}
    </>
  );
}
