import Link from "next/link";
import type { DecklistListItem } from "@/lib/api";
import { relativeTime } from "@/lib/format";
import { ColorPips } from "@/components/ColorPips";
import { CollectionChips } from "@/components/CollectionChips";
import { PrivacyBadge } from "@/components/PrivacyBadge";

// The backend serves the deck's last edit as `updated_at`; the shared Decklist type
// doesn't declare it yet, so read it here and fall back to the creation time.
function updatedAt(item: DecklistListItem): string {
  const d = item.decklist as DecklistListItem["decklist"] & { updated_at?: string };
  return d.updated_at ?? d.created_at;
}

// The dashboard's "Latest decks": the caller's most recently edited decks, newest
// first. `decks` is null while loading.
export function DashboardDecks({ decks, username }: { decks: DecklistListItem[] | null; username: string }) {
  return (
    <section style={{ marginTop: "1.5rem" }}>
      <SectionHeader title="Latest decks" seeAll={`/${username}/decks`} />
      {decks === null ? (
        <p className="muted">Loading…</p>
      ) : decks.length === 0 ? (
        <p className="empty-prompt">
          No decks yet — <Link href="/decks/new">create one</Link>
        </p>
      ) : (
        <ul style={{ listStyle: "none", margin: 0, padding: 0 }}>
          {decks.map((item) => (
            <li key={item.decklist.id} style={rowStyle}>
              <Link href={`/decks/${item.decklist.id}`} style={{ fontWeight: 550 }}>
                {item.decklist.name}
              </Link>
              <ColorPips bits={item.decklist.color_identity} splash={item.decklist.splash_colors} />
              <CollectionChips collections={item.collections} />
              {!item.decklist.is_public && <PrivacyBadge isPublic={false} />}
              <span className="muted" style={timeStyle}>
                {relativeTime(updatedAt(item))}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function SectionHeader({ title, seeAll }: { title: string; seeAll: string }) {
  return (
    <div style={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", gap: "1rem" }}>
      <h2 style={{ margin: "0 0 0.5rem" }}>{title}</h2>
      <Link href={seeAll} style={{ fontSize: "0.88rem" }}>
        See all
      </Link>
    </div>
  );
}

export const rowStyle: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  flexWrap: "wrap",
  gap: "0.5rem",
  padding: "0.45rem 0",
  borderBottom: "1px solid var(--border)",
};

export const timeStyle: React.CSSProperties = {
  marginLeft: "auto",
  fontSize: "0.82rem",
  whiteSpace: "nowrap",
};
