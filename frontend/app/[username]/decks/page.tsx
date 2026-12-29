import Link from "next/link";
import { notFound } from "next/navigation";
import { getProfile, listDecklists } from "@/lib/api";
import { DeckTable } from "@/components/DeckTable";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { Cluster, Stack } from "@/components/layout";
import styles from "./page.module.css";

export const dynamic = "force-dynamic";

// Every deck of this user's that the viewer can read, newest edit first. The profile
// fetch is the username lookup (404 → notFound) and says whether the viewer is the
// owner; both it and the deck list are optional-auth, so the page works signed out.
// ?q/?sort/?dir are read server-side so a linked filter renders on first paint.
export default async function UserDecksPage({
  params,
  searchParams,
}: {
  params: { username: string };
  searchParams: { q?: string; sort?: string; dir?: string };
}) {
  const profile = await getProfile(params.username);
  if (!profile) notFound();
  const { user, is_self } = profile;

  // Null is an unavailable list (backend down, or a stub): render it as empty.
  const decks = (await listDecklists({ user: user.id, sort: "updated" })) ?? [];

  const heading = (
    <Stack as="header" gap="xs" className={styles.heading}>
      <p className="muted">
        <Link href={`/${user.username}`}>{user.display_name}</Link>
      </p>
      <h1>Decks</h1>
    </Stack>
  );
  const newDeck = is_self && (
    <Link href="/decks/new" className="button">
      New deck
    </Link>
  );

  return (
    <>
      <SessionAnnouncementBanners
        locations={is_self ? ["own_profile", "all_profiles"] : ["all_profiles"]}
      />
      <main className="container">
        {decks.length === 0 ? (
          <Stack gap="sm">
            <Cluster justify="between" align="baseline" gap="md">
              {heading}
              {newDeck}
            </Cluster>
            <p className="empty-prompt">
              {is_self ? (
                <>
                  You have no decks yet. <Link href="/decks/new">Create one</Link>.
                </>
              ) : (
                "No decks to show."
              )}
            </p>
          </Stack>
        ) : (
          <DeckTable
            decks={decks}
            showCollections
            showPrivacy
            syncUrl
            initialQuery={searchParams.q ?? ""}
            initialSort={{ key: searchParams.sort, dir: searchParams.dir }}
            heading={heading}
            actions={newDeck}
          />
        )}
      </main>
    </>
  );
}
