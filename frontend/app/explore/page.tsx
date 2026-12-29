"use client";

import { useEffect, useState, type ReactNode } from "react";
import {
  exploreCubes,
  exploreDecks,
  type DecklistListItem,
  type ExploreCube,
  type ExploreSort,
} from "@/lib/api";
import { DeckTile } from "@/components/DeckTile";
import { CubeTile } from "@/components/CubeTile";
import { AutoGrid, Stack } from "@/components/layout";

// The tile column minimum: four across the 1040px container, three on a tablet, one on
// a phone.
const TILE_MIN = "13.75rem";

const ROW_SIZE = 12;

// undefined while loading. A failed read comes back null and renders as the row's
// empty state: the page has nothing else to say about an outage, and a signed-out
// visitor shouldn't meet an error on the one page made for them.
type Rows<T> = Record<ExploreSort, T[] | null | undefined>;

// The public showcase: the most-starred and the newest public decks and cubes. The
// same for every visitor apart from their own `starred` flags, so it works signed out.
// Client-rendered, like the landing it is linked from, so the session cookie rides
// along and the four reads go out together.
export default function Explore() {
  const [decks, setDecks] = useState<Rows<DecklistListItem>>({
    popular: undefined,
    recent: undefined,
  });
  const [cubes, setCubes] = useState<Rows<ExploreCube>>({
    popular: undefined,
    recent: undefined,
  });

  useEffect(() => {
    let live = true;
    const sorts: ExploreSort[] = ["popular", "recent"];
    for (const sort of sorts) {
      exploreDecks(sort, ROW_SIZE).then(
        (r) => live && setDecks((s) => ({ ...s, [sort]: r })),
      );
      exploreCubes(sort, ROW_SIZE).then(
        (r) => live && setCubes((s) => ({ ...s, [sort]: r })),
      );
    }
    return () => {
      live = false;
    };
  }, []);

  return (
    <Stack as="main" className="container explore" gap="lg">
      <h1>Explore</h1>

      <ExploreSection title="Decks">
        <ExploreRow title="Popular" items={decks.popular} empty="No public decks yet.">
          {(d) => <DeckTile key={d.decklist.id} item={d} />}
        </ExploreRow>
        <ExploreRow title="Recent" items={decks.recent} empty="No public decks yet.">
          {(d) => <DeckTile key={d.decklist.id} item={d} />}
        </ExploreRow>
      </ExploreSection>

      <ExploreSection title="Cubes">
        <ExploreRow title="Popular" items={cubes.popular} empty="No public cubes yet.">
          {exploreCubeTile}
        </ExploreRow>
        <ExploreRow title="Recent" items={cubes.recent} empty="No public cubes yet.">
          {exploreCubeTile}
        </ExploreRow>
      </ExploreSection>
    </Stack>
  );
}

// A titled group of rows: the section head, then its rows a step further apart than
// the head is from the first one.
function ExploreSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Stack as="section" gap="sm">
      <div className="section-head">
        <h2 className="section-title">{title}</h2>
      </div>
      <Stack gap="md">{children}</Stack>
    </Stack>
  );
}

// An Explore cube carries every line a cube tile can show.
function exploreCubeTile(c: ExploreCube) {
  return (
    <CubeTile
      key={c.cube.id}
      cube={c.cube}
      coverCardIds={c.cover_card_ids}
      deckCount={c.deck_count}
      cardCount={c.card_count}
      owner={c.owner}
      engagement={c}
    />
  );
}

// One titled grid of tiles: skeletons while loading, the empty line for an empty or
// failed read, otherwise a tile per item.
function ExploreRow<T>({
  title,
  items,
  empty,
  children,
}: {
  title: string;
  items: T[] | null | undefined;
  empty: string;
  children: (item: T) => ReactNode;
}) {
  let body: ReactNode;
  if (items === undefined) {
    // AutoGrid takes no aria props, so the busy state sits on a wrapper.
    body = (
      <div aria-busy="true" aria-label={`Loading ${title.toLowerCase()}`}>
        <AutoGrid min={TILE_MIN}>
          {Array.from({ length: ROW_SIZE }, (_, i) => (
            <div
              key={i}
              className="item-tile item-tile--skeleton"
              aria-hidden="true"
            />
          ))}
        </AutoGrid>
      </div>
    );
  } else if (!items || items.length === 0) {
    body = <p className="empty-prompt">{empty}</p>;
  } else {
    body = <AutoGrid min={TILE_MIN}>{items.map(children)}</AutoGrid>;
  }
  return (
    <Stack gap="sm">
      <h3 className="explore-row-title">{title}</h3>
      {body}
    </Stack>
  );
}
