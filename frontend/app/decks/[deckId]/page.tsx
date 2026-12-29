import Link from "next/link";
import { notFound } from "next/navigation";
import { getDecklist, type Collection, type Combo } from "@/lib/api";
import { Avatar } from "@/components/Avatar";
import { ColorPips } from "@/components/ColorPips";
import { CardBrowser } from "@/components/CardBrowser";
import { CollectionChips } from "@/components/CollectionChips";
import { ComboList } from "@/components/ComboList";
import { DeckPrimer } from "@/components/DeckPrimer";
import { Markdown } from "@/components/Markdown";
import { ObjectEngagement } from "@/components/ObjectEngagement";
import { DeckPrivacyToggle } from "@/components/DeckPrivacyToggle";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import type { CardGroupKey } from "@/lib/colors";
import { StatTile } from "@/components/StatTile";
import { OwnerActions } from "@/components/OwnerActions";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { fmtDate, pct } from "@/lib/format";
import { formatLabel } from "@/lib/formats";

const DECK_MAX_COLS = 5;

// A deck opens in its boards, which are a fact about the deck rather than an order.
const DECK_GROUPINGS: CardGroupKey[] = ["board", "color", "cmc", "type", "none"];

// Combos are configured per cube, so they're shown under the collection they belong
// to. Only collections the viewer can read are listed, and a combo whose cube isn't
// among them is left out rather than shown without its cube.
function combosByCollection(collections: Collection[], combos: Combo[]) {
  return collections
    .map((c) => ({ collection: c, combos: combos.filter((k) => k.cube_id === c.id) }))
    .filter((g) => g.combos.length > 0);
}

// The deck's own page. The read is per viewer (privacy), so it renders per request;
// the backend 404s a deck the viewer can't read, which lands here as null.
export default async function DeckPage({ params }: { params: { deckId: string } }) {
  const detail = await getDecklist(params.deckId);
  if (!detail) notFound();

  const { decklist: d, cards, user } = detail;
  const collections = detail.collections ?? [];
  // Absent until the backend sends it; every reference then renders unresolved.
  const cardRefs = detail.card_refs ?? [];
  const comboGroups = combosByCollection(collections, detail.combos ?? []);
  const unresolved = cards.filter((c) => !c.is_resolved);
  // A record belongs to a deck's collections: a standalone deck keeps any stored W-L
  // but hides it until the deck is filed again.
  const inCollection = collections.length > 0;

  return (
    <>
      <SessionAnnouncementBanners locations={["deck_pages"]} />
      <main className="container">
        <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
          <h1 style={{ margin: 0 }}>{d.name}</h1>
          <ColorPips bits={d.color_identity} splash={d.splash_colors} showCode />
          <PrivacyBadge isPublic={d.is_public} />
          <ObjectEngagement
            kind="deck"
            id={d.id}
            ownerId={d.user_id}
            // Only the three counts: the whole detail would ship every card to the client.
            engagement={{
              view_count: detail.view_count,
              star_count: detail.star_count,
              starred: detail.starred,
            }}
          />
        </div>
        <p className="muted">
          {user && (
            <>
              by{" "}
              <span className="owner-inline">
                <Avatar avatar={user.avatar} size={20} />
                <Link href={`/${encodeURIComponent(user.username)}`}>{user.display_name}</Link>
              </span>{" "}
              ·{" "}
            </>
          )}
          {fmtDate(d.played_at)} · {d.card_count} cards
          {d.format && <> · {formatLabel(d.format)}</>}
          {d.archetype && <> · {d.archetype}</>}
        </p>
        <p style={{ margin: "0.25rem 0" }}>
          <CollectionChips collections={collections} />
        </p>
        {/* Divs, not <p>s: a card reference's hover preview and the primer overlay are
            divs, and a div inside a <p> breaks hydration. */}
        {d.description && (
          <div style={{ margin: "1rem 0" }}>
            <Markdown profile="inline" source={d.description} cardRefs={cardRefs} />
          </div>
        )}
        {d.primer && (
          <div style={{ margin: "0.5rem 0" }}>
            <DeckPrimer deckName={d.name} primer={d.primer} cardRefs={cardRefs} />
          </div>
        )}

        <OwnerActions
          deckId={d.id}
          ownerId={d.user_id}
          gamesPlayed={d.games_played}
          inCollection={inCollection}
        />
        <DeckPrivacyToggle deckId={d.id} ownerId={d.user_id} isPublic={d.is_public} />

        {inCollection && d.games_played > 0 && (
          <div
            className="grid"
            style={{ gridTemplateColumns: "repeat(auto-fit, minmax(120px, 1fr))", margin: "1rem 0" }}
          >
            <StatTile value={`${d.wins}-${d.losses}`} label="Record (W-L)" />
            <StatTile value={pct(d.winrate)} label="Winrate" />
            <StatTile value={String(d.games_played)} label="Games" />
          </div>
        )}

        {cards.length === 0 ? (
          <p className="muted" style={{ marginTop: "1rem" }}>
            This deck has no cards yet.
          </p>
        ) : (
          <div style={{ marginTop: "1.5rem" }}>
            <CardBrowser
              cards={cards}
              groupings={DECK_GROUPINGS}
              maxCols={DECK_MAX_COLS}
              countQuantity
              searchable={false}
            />
          </div>
        )}

        {comboGroups.map((g) => (
          <ComboList
            key={g.collection.id}
            combos={g.combos}
            title={`Combos in ${g.collection.name}`}
          />
        ))}

        {unresolved.length > 0 && (
          <p className="muted" style={{ marginTop: "1.5rem", fontSize: "0.85rem" }}>
            Not shown — {unresolved.length} card{unresolved.length > 1 ? "s" : ""} could not be matched
            to the card database: {unresolved.map((c) => c.card_name).join(", ")}
          </p>
        )}

        {d.source_url && (
          <p style={{ marginTop: "1rem" }}>
            <a href={d.source_url} target="_blank" rel="noreferrer">
              Source ↗
            </a>
          </p>
        )}
      </main>
    </>
  );
}
