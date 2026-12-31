import { getPublicDecklist, type DecklistDetail } from "@/lib/api";
import {
  OG_CONTENT_TYPE,
  OG_SIZE,
  loadCardArt,
  renderShareImage,
  siteDefaultImage,
} from "@/lib/og";
import { SITE_NAME } from "@/lib/site";

// The deck's link preview. Read as a signed-out visitor, so a private deck its owner
// unfurls gets the site default and its name and cards never reach the image.
export const alt = `${SITE_NAME} deck`;
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default async function DeckOpengraphImage({
  params,
}: {
  params: { deckId: string };
}) {
  const detail = await getPublicDecklist(params.deckId);
  if (!detail) return siteDefaultImage();
  // A cover that fails to load is dropped; the rest keep their order.
  const art = await Promise.all((detail.cover_card_ids ?? []).map(loadCardArt));
  return renderShareImage({
    title: detail.decklist.name,
    subtitle: deckShareSubtitle(detail),
    artSrcs: art.filter((src): src is string => src !== null),
  });
}

// "by <owner> · <colors> · <n> cards", leaving out whatever the deck lacks.
function deckShareSubtitle(detail: DecklistDetail): string {
  const parts = [
    detail.user?.display_name ? `by ${detail.user.display_name}` : "",
    detail.color_string ?? "",
    `${detail.decklist.card_count} cards`,
  ];
  return parts.filter(Boolean).join(" · ");
}
