import { OG_CONTENT_TYPE, OG_SIZE, siteDefaultImage } from "@/lib/og";
import { SITE_DESCRIPTION, SITE_NAME } from "@/lib/site";

// The site-wide preview. Every page without its own image segment inherits it.
export const alt = `${SITE_NAME}: ${SITE_DESCRIPTION}`;
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function OpengraphImage() {
  return siteDefaultImage();
}
