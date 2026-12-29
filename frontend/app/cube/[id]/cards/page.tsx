import { apiGetOptional, type CubeView, type CubeCard } from "@/lib/api";
import { CardBrowser } from "@/components/CardBrowser";
import type { CardGroupKey } from "@/lib/colors";
import { Stack } from "@/components/layout";
import styles from "./page.module.css";

export const revalidate = 300;

// A pool has no boards; it opens in its color sections.
const POOL_GROUPINGS: CardGroupKey[] = ["color", "cmc", "type", "none"];

function fmtDate(s?: string): string {
  if (!s) return "never";
  const d = new Date(s);
  return isNaN(d.getTime()) ? "—" : d.toLocaleDateString();
}

const MOXFIELD_URL = (publicId: string) => `https://www.moxfield.com/decks/${publicId}`;

export default async function CubeCardsPage({ params }: { params: { id: string } }) {
  const [view, cardsRaw] = await Promise.all([
    apiGetOptional<CubeView>(`/cubes/${params.id}`, 300),
    apiGetOptional<CubeCard[]>(`/cubes/${params.id}/cards`, 300),
  ]);
  const cards = cardsRaw ?? [];

  return (
    <Stack>
      {view && (
        <p className="muted">
          {view.card_count} cards
          {view.unique_count !== view.card_count && <> ({view.unique_count} unique)</>} · synced{" "}
          {fmtDate(view.cube.last_synced_at)}
          {view.cube.moxfield_public_id && (
            <>
              {" · "}
              <a href={MOXFIELD_URL(view.cube.moxfield_public_id)} target="_blank" rel="noreferrer">
                Moxfield ↗
              </a>
            </>
          )}
        </p>
      )}
      {view?.cube.description && <p className={styles.description}>{view.cube.description}</p>}

      {cards.length === 0 ? (
        <p className="muted">This cube has no cards yet.</p>
      ) : (
        <CardBrowser
          cards={cards}
          groupings={POOL_GROUPINGS}
          countQuantity
          placeholder="Search the cube…"
        />
      )}
    </Stack>
  );
}
