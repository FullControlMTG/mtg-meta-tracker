// The only hosts whose images a primer may embed. Anything else renders as a plain link:
// an arbitrary image URL would let an author track readers (an <img> fetches on render,
// a link only on click) or post anything at all into a public deck page.
export const SCRYFALL_IMAGE_HOSTS: readonly string[] = [
  "cards.scryfall.io",
  "svgs.scryfall.io",
];

// https only, and an exact host match: `host` (not `hostname`) so a non-default port
// fails too, and no suffix matching, so cards.scryfall.io.evil.com fails.
export function isAllowedImageUrl(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return false;
  }
  return parsed.protocol === "https:" && SCRYFALL_IMAGE_HOSTS.includes(parsed.host);
}
