import Image from "next/image";
import type { Placed } from "@/lib/hover";

// The floating card image shown while a card name is hovered (a stats row, a [[card]]
// reference). Place it with placeFloating(x, y, CARD_PREVIEW_W, CARD_PREVIEW_H); it is
// position: fixed, which lib/hover.ts explains. Decorative: the hovered link already
// names the card.

export const CARD_PREVIEW_W = 240;
// MTG card aspect ratio.
export const CARD_PREVIEW_H = Math.round(CARD_PREVIEW_W * (88 / 63));

export function CardPreview({ src, left, top }: Placed & { src: string }) {
  return (
    <div
      className="card-preview"
      style={{ left, top, width: CARD_PREVIEW_W }}
      aria-hidden="true"
    >
      <Image src={src} alt="" width={CARD_PREVIEW_W} height={CARD_PREVIEW_H} unoptimized />
    </div>
  );
}
