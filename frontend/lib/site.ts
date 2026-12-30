// Site identity for share metadata: the canonical origin, name and brand color that
// link previews (Open Graph, Twitter cards) are built from.

// SITE_URL overrides the canonical origin, e.g. for a staging host. Read at build
// time for statically rendered pages, so it must be set for `next build` too.
export const SITE_URL = (process.env.SITE_URL || "https://decks.fullcontrolmtg.com").replace(
  /\/+$/,
  "",
);
export const SITE_NAME = "FullControlMTG Deckbuilder";
export const SITE_DESCRIPTION = "Meta analysis for your local cube playgroup.";
// The light-mode --accent in globals.css.
export const BRAND_THEME_COLOR = "#2a78d6";

export function absoluteUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) return path;
  return `${SITE_URL}${path.startsWith("/") ? "" : "/"}${path}`;
}
