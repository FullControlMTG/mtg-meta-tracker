import Link from "next/link";
import type { DecklistListItem } from "@/lib/api";
import { CardArtBackground } from "@/components/CardArtBackground";
import { ColorPips } from "@/components/ColorPips";
import { Avatar } from "@/components/Avatar";
import { EngagementStats } from "@/components/EngagementStats";
import { formatLabel } from "@/lib/formats";

// One deck as a tile (Explore, profile pins): name, colors, format, archetype, owner
// and its counts over the deck's cover art. The whole tile is the link, so a phone gets
// one big target rather than a small name. `showOwner` is off where the owner is the page's
// subject (their own profile).
export function DeckTile({
  item,
  showOwner = true,
}: {
  item: DecklistListItem;
  showOwner?: boolean;
}) {
  const d = item.decklist;
  const owner =
    showOwner && item.user ? item.user.display_name || item.user.username : null;
  return (
    <Link
      href={`/decks/${d.id}`}
      className={item.cover_card_ids.length > 0 ? "item-tile item-tile--art" : "item-tile"}
    >
      <CardArtBackground cardIds={item.cover_card_ids} />
      <span className="item-tile-title" title={d.name}>
        {d.name}
      </span>
      <span className="item-tile-meta">
        <ColorPips bits={d.color_identity} splash={d.splash_colors} />
        {d.format && <span className="item-tile-tag">{formatLabel(d.format)}</span>}
        {d.archetype && <span className="item-tile-tag">{d.archetype}</span>}
      </span>
      {owner && (
        <span className="item-tile-owner" title={owner}>
          <Avatar avatar={item.user?.avatar} size={20} />
          <span className="item-tile-owner-name">by {owner}</span>
        </span>
      )}
      <span className="item-tile-foot">
        <EngagementStats views={item.view_count} stars={item.star_count} />
      </span>
    </Link>
  );
}
