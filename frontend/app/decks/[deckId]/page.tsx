import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getDecklist, getPublicDecklist, type Collection, type Combo } from "@/lib/api";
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
import { fmtDate, isoDay, pct } from "@/lib/format";
import { formatLabel } from "@/lib/formats";
import { truncateDescription } from "@/lib/og";
import { SITE_NAME, absoluteUrl } from "@/lib/site";
import { AutoGrid, PageHeader, Stack } from "@/components/layout";
import styles from "./page.module.css";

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

// Share metadata reads the deck as a signed-out visitor, apart from the page's own
// per-viewer read: a private or missing deck returns {} and keeps the site defaults,
// so an owner unfurling their private deck leaks nothing. The image comes from the
// opengraph-image file convention. openGraph and twitter replace the root layout's
// wholesale, so the site-wide fields are repeated here.
export async function generateMetadata({
  params,
}: {
  params: { deckId: string };
}): Promise<Metadata> {
  const detail = await getPublicDecklist(params.deckId);
  if (!detail) return {};
  const name = detail.decklist.name;
  const description =
    truncateDescription(detail.decklist.description) || `A deck on ${SITE_NAME}`;
  return {
    title: `${name} — ${SITE_NAME}`,
    description,
    openGraph: {
      title: name,
      description,
      url: absoluteUrl(`/decks/${encodeURIComponent(detail.decklist.id)}`),
      siteName: SITE_NAME,
      type: "website",
      locale: "en_US",
    },
    twitter: { title: name, description, card: "summary_large_image" },
  };
}

// The deck's own page. The read is per viewer (privacy), so it renders per request;
// the backend 404s a deck the viewer can't read, which lands here as null.
export default async function DeckPage({ params }: { params: { deckId: string } }) {
  const detail = await getDecklist(params.deckId);
  if (!detail) notFound();

  const { decklist: d, cards, user } = detail;
  const collections = detail.collections ?? [];
  const cardRefs = detail.card_refs ?? [];
  const comboGroups = combosByCollection(collections, detail.combos ?? []);
  const unresolved = cards.filter((c) => !c.is_resolved);
  // A record belongs to a deck's collections: a standalone deck keeps any stored W-L
  // but hides it until the deck is filed again.
  const inCollection = collections.length > 0;

  const hasRecord = inCollection && d.games_played > 0;

  return (
    <>
      <SessionAnnouncementBanners locations={["deck_pages"]} />
      <Stack as="main" gap="lg" className="container">
        <PageHeader
          title={d.name}
          meta={
            <>
              <ColorPips bits={d.color_identity} splash={d.splash_colors} showCode />
              <PrivacyBadge isPublic={d.is_public} />
              <span className={`muted ${styles.byline}`}>
                {user && (
                  <>
                    by{" "}
                    <span className="owner-inline">
                      <Avatar avatar={user.avatar} size={20} />
                      <Link href={`/${encodeURIComponent(user.username)}`}>
                        {user.display_name}
                      </Link>
                    </span>{" "}
                    ·{" "}
                  </>
                )}
                {d.played_at && <>Played {fmtDate(d.played_at)} · </>}
                Created {fmtDate(d.created_at)} · {d.card_count} cards
                {isoDay(d.updated_at) !== isoDay(d.created_at) && (
                  <> · Updated {fmtDate(d.updated_at)}</>
                )}
                {d.format && <> · {formatLabel(d.format)}</>}
                {d.archetype && <> · {d.archetype}</>}
              </span>
            </>
          }
          // The one action bar: it wraps on a phone rather than hiding anything. The
          // owner-only items render nothing for everyone else.
          actions={
            <>
              <ObjectEngagement
                kind="deck"
                id={d.id}
                ownerId={d.user_id}
                // Only the three counts: the whole detail would ship every card to the
                // client.
                engagement={{
                  view_count: detail.view_count,
                  star_count: detail.star_count,
                  starred: detail.starred,
                }}
              />
              {d.primer && (
                <DeckPrimer deckName={d.name} primer={d.primer} cardRefs={cardRefs} />
              )}
              <OwnerActions
                deckId={d.id}
                ownerId={d.user_id}
                gamesPlayed={d.games_played}
                inCollection={inCollection}
              />
              <DeckPrivacyToggle deckId={d.id} ownerId={d.user_id} isPublic={d.is_public} />
            </>
          }
        >
          <div>
            <CollectionChips collections={collections} />
          </div>
        </PageHeader>

        {(d.description || hasRecord) && (
          <Stack as="section">
            {/* A div, not a <p>: a card reference's hover preview is a div, and a div
                inside a <p> breaks hydration. */}
            {d.description && (
              <div className={styles.description}>
                <Markdown profile="inline" source={d.description} cardRefs={cardRefs} />
              </div>
            )}
            {hasRecord && (
              <AutoGrid min="7rem">
                <StatTile value={`${d.wins}-${d.losses}`} label="Record (W-L)" />
                <StatTile value={pct(d.winrate)} label="Winrate" />
                <StatTile value={String(d.games_played)} label="Games" />
              </AutoGrid>
            )}
          </Stack>
        )}

        <Stack gap="lg">
          {cards.length === 0 ? (
            <p className="muted">This deck has no cards yet.</p>
          ) : (
            <CardBrowser
              cards={cards}
              groupings={DECK_GROUPINGS}
              maxCols={DECK_MAX_COLS}
              countQuantity
              searchable={false}
            />
          )}

          {comboGroups.map((g) => (
            <ComboList
              key={g.collection.id}
              combos={g.combos}
              title={`Combos in ${g.collection.name}`}
            />
          ))}

          {unresolved.length > 0 && (
            <p className={`muted ${styles.note}`}>
              Not shown — {unresolved.length} card{unresolved.length > 1 ? "s" : ""} could not
              be matched to the card database: {unresolved.map((c) => c.card_name).join(", ")}
            </p>
          )}

          {d.source_url && (
            <p>
              <a href={d.source_url} target="_blank" rel="noreferrer">
                Source ↗
              </a>
            </p>
          )}
        </Stack>
      </Stack>
    </>
  );
}
