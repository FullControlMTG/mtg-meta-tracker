import Link from "next/link";
import type { Cube, CubeRole, Engagement, PublicUser } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { plural } from "@/lib/format";
import { CardArtBackground } from "@/components/CardArtBackground";
import { EngagementStats } from "@/components/EngagementStats";
import { RoleBadge } from "@/components/RoleBadge";
import { cx } from "@/lib/cx";
import styles from "./ItemTile.module.css";

// One cube as a tile over its cover art. Explore and a profile's pins carry different
// fields, so each line shows only when its caller has it: Explore passes the owner,
// card count and engagement; a pin passes the profile owner's role. The whole tile is
// the link. The art modifier is only set when there is art, so a tile with no covers
// keeps the plain surface look.
export function CubeTile({
  cube,
  coverCardIds,
  deckCount,
  cardCount,
  owner,
  role,
  engagement,
}: {
  cube: Cube;
  coverCardIds: string[];
  deckCount: number;
  cardCount?: number;
  owner?: PublicUser;
  role?: CubeRole;
  engagement?: Engagement;
}) {
  const ownerName = owner ? owner.display_name || owner.username : null;
  return (
    <Link
      href={cubePath(cube.id)}
      className={coverCardIds.length > 0 ? "item-tile item-tile--art" : "item-tile"}
    >
      <CardArtBackground cardIds={coverCardIds} />
      <span className="item-tile-title" title={cube.name}>
        {cube.name}
      </span>
      <span className={cx("item-tile-meta", styles.meta)}>
        {role && <RoleBadge role={role} />}
        <span className={styles.truncate}>
          {plural(deckCount, "deck")}
          {cardCount !== undefined && <> · {plural(cardCount, "card")}</>}
        </span>
      </span>
      {ownerName && (
        <span className="item-tile-owner" title={ownerName}>
          {/* The name in its own span: a bare text node in the flex line can't carry
              an ellipsis. */}
          <span className="item-tile-owner-name">by {ownerName}</span>
        </span>
      )}
      {engagement && (
        <span className="item-tile-foot">
          <EngagementStats views={engagement.view_count} stars={engagement.star_count} />
        </span>
      )}
    </Link>
  );
}
