import Link from "next/link";
import type { DecklistListItem } from "@/lib/api";
import { relativeTime } from "@/lib/format";
import { ColorPips } from "@/components/ColorPips";
import { CollectionChips } from "@/components/CollectionChips";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import {
  DashboardSection,
  dashboardRowStyle,
  dashboardTimeStyle,
} from "@/components/DashboardSection";

// The backend serves the deck's last edit as `updated_at`; the shared Decklist type
// doesn't declare it yet, so read it here and fall back to the creation time.
function updatedAt(item: DecklistListItem): string {
  const d = item.decklist as DecklistListItem["decklist"] & { updated_at?: string };
  return d.updated_at ?? d.created_at;
}

// The dashboard's "Latest decks": the caller's most recently edited decks, newest
// first. `decks` is null while loading.
export function DashboardDecks({
  decks,
  username,
}: {
  decks: DecklistListItem[] | null;
  username: string;
}) {
  return (
    <DashboardSection
      title="Latest decks"
      seeAll={`/${username}/decks`}
      loading={decks === null}
      empty={
        decks?.length === 0 ? (
          <>
            No decks yet — <Link href="/decks/new">create one</Link>
          </>
        ) : null
      }
    >
      {decks?.map((item) => (
        <li key={item.decklist.id} style={dashboardRowStyle}>
          <Link href={`/decks/${item.decklist.id}`} style={{ fontWeight: 550 }}>
            {item.decklist.name}
          </Link>
          <ColorPips bits={item.decklist.color_identity} splash={item.decklist.splash_colors} />
          <CollectionChips collections={item.collections} />
          {!item.decklist.is_public && <PrivacyBadge isPublic={false} />}
          <span className="muted" style={dashboardTimeStyle}>
            {relativeTime(updatedAt(item))}
          </span>
        </li>
      ))}
    </DashboardSection>
  );
}
