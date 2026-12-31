import { apiGetPublic, type CubeView } from "@/lib/api";
import { OG_CONTENT_TYPE, OG_SIZE, loadCardArt, renderShareImage, siteDefaultImage } from "@/lib/og";
import { SITE_NAME } from "@/lib/site";

// The cube's link preview, shared by every tab under /cube/<id>. The cube is read as
// a signed-out visitor, so a private or missing cube gets the site default and its
// name and cards never reach the image.
export const alt = `${SITE_NAME} cube`;
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default async function CubeOpengraphImage({ params }: { params: { id: string } }) {
  const view = await apiGetPublic<CubeView>(`/cubes/${encodeURIComponent(params.id)}`);
  if (!view) return siteDefaultImage();
  return renderShareImage({
    title: view.cube.name,
    subtitle: `Cube · ${view.card_count} cards`,
    // The backend sends null, not [], for a cube with no covers.
    artSrcs: await loadCoverArt(view.cover_card_ids ?? []),
  });
}

// loadCoverArt fetches the covers in order, dropping any that fail to load.
async function loadCoverArt(cardIds: string[]): Promise<string[]> {
  const art = await Promise.all(cardIds.map(loadCardArt));
  return art.filter((src): src is string => src !== null);
}
