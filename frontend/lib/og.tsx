// Link-preview images (Open Graph and Twitter cards). Server-only: it imports sharp
// and reads card art from the backend origin directly.

import { ImageResponse } from "next/og";
import type { CSSProperties } from "react";
import sharp from "sharp";
import { BRAND_THEME_COLOR, SITE_DESCRIPTION, SITE_NAME } from "./site";

export const OG_SIZE = { width: 1200, height: 630 };
// JPEG, not Satori's PNG: a photo-like 1200x630 PNG is ~1 MB, which some crawlers
// drop (WhatsApp ignores images over ~300 KB). The same image as JPEG is a fraction.
export const OG_CONTENT_TYPE = "image/jpeg";

const JPEG_QUALITY = 80;
// The dark-mode --page in globals.css.
const BACKGROUND = "#0d0d0d";
const TITLE_COLOR = "#ffffff";
const SUBTITLE_COLOR = "#c3c2b7";
const PADDING = 64;
const MAX_ART = 3;
const ART_TIMEOUT_MS = 5000;
// Card images are immutable per id (the proxy serves them `immutable`).
const ART_REVALIDATE_SECONDS = 86400;
// Satori decodes only PNG and JPEG; anything else would fail the whole render.
const ART_MIME_TYPES = new Set(["image/png", "image/jpeg"]);

// The tiles' seams (components/CardArtBackground.tsx) in pixels: 2 or 3 art crops
// side by side, split by "/" diagonals 20° off vertical, each panel after the first
// fading in across its seam. Each panel is clip-pathed to its band, widened by
// SEAM_W past every inner seam, and masked by a gradient perpendicular to the seam.
const { width: W, height: H } = OG_SIZE;
// How far a seam leans either side of its midpoint.
const HALF_LEAN = (Math.tan((20 * Math.PI) / 180) * H) / 2;
const SEAM_W = 0.03 * W; // horizontal overlap on each side of a seam
const FADE_W = SEAM_W * Math.cos((20 * Math.PI) / 180); // that overlap across the seam
// Where a seam at fraction f of the width falls on a 110deg gradient line over W×H.
const SEAM_SIN = Math.sin((110 * Math.PI) / 180);
const SEAM_COS = Math.abs(Math.cos((110 * Math.PI) / 180));
const seamPos = (f: number) => f * W * SEAM_SIN + (H * SEAM_COS) / 2;

export interface ShareImage {
  title: string;
  subtitle?: string;
  artSrcs: string[];
}

type CaptionProps = Pick<ShareImage, "title" | "subtitle"> & { centered: boolean };

// renderShareImage draws a 1200x630 JPEG preview: up to three art crops side by
// side, faded into each other across diagonal seams, under a dark scrim with the
// title bottom-left, or with no art the title centered on the page color. Text
// uses next/og's default font, so no font file.
export function renderShareImage(props: ShareImage): Promise<Response> {
  return toJpegResponse(new ImageResponse(<ShareLayout {...props} />, OG_SIZE));
}

export function siteDefaultImage(): Promise<Response> {
  return renderShareImage({ title: SITE_NAME, subtitle: SITE_DESCRIPTION, artSrcs: [] });
}

// loadCardArt returns a card's art crop as a data: URI, or null on any failure. A
// preview with a missing card is still a preview, so this never throws. It sends no
// cookies: the image proxy is public, and the result is shared across visitors.
export async function loadCardArt(cardId: string): Promise<string | null> {
  try {
    const url = `${backendOrigin()}/api/cards/${encodeURIComponent(cardId)}/image?v=art_crop`;
    const res = await fetch(url, {
      next: { revalidate: ART_REVALIDATE_SECONDS },
      signal: AbortSignal.timeout(ART_TIMEOUT_MS),
    });
    if (!res.ok) return null;
    const mime = (res.headers.get("content-type") ?? "").split(";")[0].trim();
    if (!ART_MIME_TYPES.has(mime)) return null;
    const data = Buffer.from(await res.arrayBuffer());
    return `data:${mime};base64,${data.toString("base64")}`;
  } catch (e) {
    console.warn(`card art ${cardId}: fetch failed`, e);
    return null;
  }
}

// truncateDescription shortens s to at most max characters, cutting at a word
// boundary and ending in "…". Empty or missing input gives "".
export function truncateDescription(s: string | null | undefined, max = 200): string {
  const text = (s ?? "").replace(/\s+/g, " ").trim();
  if (text.length <= max) return text;
  // The last space in the first max characters leaves room for the ellipsis.
  const cut = text.slice(0, max);
  const space = cut.lastIndexOf(" ");
  // One unbroken word longer than max has no boundary to cut at.
  const head = space > 0 ? cut.slice(0, space) : cut.slice(0, max - 1);
  return head.replace(/[\s.,;:!?—–-]+$/, "") + "…";
}

function backendOrigin(): string {
  return process.env.BACKEND_ORIGIN ?? "http://localhost:8080";
}

function Wordmark() {
  return (
    <div
      style={{
        position: "absolute",
        top: PADDING,
        left: PADDING,
        fontSize: 24,
        fontWeight: 700,
        color: BRAND_THEME_COLOR,
        // Keeps the blue legible over bright art; the scrim only covers the bottom.
        textShadow: "0 2px 8px rgba(0,0,0,0.7)",
      }}
    >
      {SITE_NAME}
    </div>
  );
}

function panelStyle(i: number, n: number): CSSProperties {
  const lo = (i / n) * W;
  const hi = ((i + 1) / n) * W;
  const leftTop = i === 0 ? 0 : lo + HALF_LEAN - SEAM_W;
  const leftBot = i === 0 ? 0 : lo - HALF_LEAN - SEAM_W;
  const rightTop = i === n - 1 ? W : hi + HALF_LEAN + SEAM_W;
  const rightBot = i === n - 1 ? W : hi - HALF_LEAN + SEAM_W;
  const style: CSSProperties = {
    position: "absolute",
    top: 0,
    left: 0,
    width: W,
    height: H,
    display: "flex",
    clipPath:
      `polygon(${leftTop}px 0, ${rightTop}px 0, ` +
      `${rightBot}px ${H}px, ${leftBot}px ${H}px)`,
  };
  if (i > 0) {
    const seam = seamPos(i / n);
    style.maskImage =
      `linear-gradient(110deg, transparent ${seam - FADE_W}px, ` +
      `#000 ${seam + FADE_W}px)`;
  }
  return style;
}

// The art box spans the panel's whole slanted band, so object-fit centers each art
// in its own panel rather than on the frame.
function artBox(i: number, n: number): { left: number; width: number } {
  const pad = HALF_LEAN + SEAM_W;
  const lo = i === 0 ? 0 : (i / n) * W - pad;
  const hi = i === n - 1 ? W : ((i + 1) / n) * W + pad;
  return { left: Math.round(lo), width: Math.round(hi - lo) };
}

// An array, not a component returning a fragment: Satori drops a fragment's children.
function artPanels(srcs: string[]) {
  const n = srcs.length;
  return srcs.map((src, i) => {
    const box = artBox(i, n);
    return (
      <div key={i} style={panelStyle(i, n)}>
        <img
          src={src}
          alt=""
          width={box.width}
          height={H}
          style={{
            position: "absolute",
            top: 0,
            left: box.left,
            width: box.width,
            height: H,
            objectFit: "cover",
          }}
        />
      </div>
    );
  });
}

function Scrim() {
  return (
    <div
      style={{
        position: "absolute",
        left: 0,
        right: 0,
        bottom: 0,
        height: "55%",
        backgroundImage: "linear-gradient(to top, rgba(0,0,0,0.9), rgba(0,0,0,0))",
      }}
    />
  );
}

function Caption({ title, subtitle, centered }: CaptionProps) {
  return (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        alignItems: centered ? "center" : "flex-start",
        textAlign: centered ? "center" : "left",
        width: "100%",
        padding: PADDING,
      }}
    >
      <div
        style={{
          // lineClamp needs display: block in Satori.
          display: "block",
          lineClamp: 2,
          fontSize: 72,
          fontWeight: 700,
          lineHeight: 1.1,
          color: TITLE_COLOR,
        }}
      >
        {title}
      </div>
      {subtitle ? (
        <div style={{ marginTop: 16, fontSize: 32, color: SUBTITLE_COLOR }}>{subtitle}</div>
      ) : null}
    </div>
  );
}

function ShareLayout(props: ShareImage) {
  const art = props.artSrcs.slice(0, MAX_ART);
  const hasArt = art.length > 0;
  return (
    <div
      style={{
        position: "relative",
        width: "100%",
        height: "100%",
        display: "flex",
        alignItems: hasArt ? "flex-end" : "center",
        justifyContent: "center",
        background: BACKGROUND,
      }}
    >
      {hasArt ? artPanels(art) : null}
      {hasArt ? <Scrim /> : null}
      {/* The site default's title is the wordmark, so it isn't drawn twice. */}
      {props.title !== SITE_NAME ? <Wordmark /> : null}
      <Caption title={props.title} subtitle={props.subtitle} centered={!hasArt} />
    </div>
  );
}

async function toJpegResponse(image: ImageResponse): Promise<Response> {
  const png = Buffer.from(await image.arrayBuffer());
  const jpeg = await sharp(png)
    .flatten({ background: BACKGROUND })
    .jpeg({ quality: JPEG_QUALITY, mozjpeg: true })
    .toBuffer();
  const headers = new Headers(image.headers);
  headers.set("Content-Type", OG_CONTENT_TYPE);
  return new Response(jpeg, { headers });
}
