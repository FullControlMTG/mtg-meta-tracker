import Link from "next/link";
import type { DecklistListItem } from "@/lib/api";
import { ColorPips } from "@/components/ColorPips";
import { EngagementStats } from "@/components/EngagementStats";

// One deck on the Explore page: name, colors, owner, archetype and its counts. The
// whole tile is the link, so a phone gets one big target rather than a small name.
export function ExploreDeckTile({ item }: { item: DecklistListItem }) {
  const d = item.decklist;
  const owner = item.user ? item.user.display_name || item.user.username : null;
  return (
    <Link href={`/decks/${d.id}`} className="explore-tile">
      <span className="explore-tile-title" title={d.name}>
        {d.name}
      </span>
      <span className="explore-tile-meta">
        <ColorPips bits={d.color_identity} splash={d.splash_colors} />
        {d.archetype && <span className="explore-tile-tag">{d.archetype}</span>}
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
