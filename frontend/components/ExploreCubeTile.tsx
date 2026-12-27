import Link from "next/link";
import type { ExploreCube } from "@/lib/api";
import { EngagementStats } from "@/components/EngagementStats";

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;

// One cube on the Explore page: name, owner, how many public decks are filed under it
// and how many cards its pool holds, and its counts. The whole tile is the link.
export function ExploreCubeTile({ item }: { item: ExploreCube }) {
  const c = item.cube;
  const owner = item.owner ? item.owner.display_name || item.owner.username : null;
  return (
    <Link href={`/cube/${c.id}`} className="explore-tile">
      <span className="explore-tile-title" title={c.name}>
        {c.name}
      </span>
      <span className="explore-tile-meta">
        {plural(item.deck_count, "deck")} · {plural(item.card_count, "card")}
      </span>
      {owner && (
        <span className="explore-tile-owner" title={owner}>
          by {owner}
        </span>
      )}
      <span className="explore-tile-foot">
        <EngagementStats views={item.view_count} stars={item.star_count} />
      </span>
    </Link>
  );
}
