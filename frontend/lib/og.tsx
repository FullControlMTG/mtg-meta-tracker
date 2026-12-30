// Link-preview images (Open Graph and Twitter cards). Server-only: it imports sharp
// and reads card art from the backend origin directly.

import { ImageResponse } from "next/og";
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

export interface ShareImage {
  title: string;
  subtitle?: string;
  artSrcs: string[];
}

type CaptionProps = Pick<ShareImage, "title" | "subtitle"> & { centered: boolean };

// renderShareImage draws a 1200x630 JPEG preview: up to three art crops side by
// side under a dark scrim with the title bottom-left, or with no art the title
// centered on the page color. Text uses next/og's default font, so no font file.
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

// Equal columns with plain vertical seams. The site's deck tiles use diagonal seams,
// but Satori renders neither their clip-path masks nor rotated cuts.
function ArtColumns({ srcs }: { srcs: string[] }) {
  const width = Math.floor(OG_SIZE.width / srcs.length);
  return (
    // Satori has no `inset` shorthand.
    <div
      style={{
        position: "absolute",
        top: 0,
        left: 0,
        width: "100%",
        height: "100%",
        display: "flex",
      }}
    >
      {srcs.map((src, i) => (
        <img
          key={i}
          src={src}
          alt=""
          width={width}
          height={OG_SIZE.height}
          style={{ width, height: OG_SIZE.height, objectFit: "cover" }}
        />
      ))}
    </div>
  );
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
      {hasArt ? <ArtColumns srcs={art} /> : null}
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
