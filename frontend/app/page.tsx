"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  listDecklists,
  listUserCubes,
  type DecklistListItem,
  type PublicUser,
  type UserCube,
} from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { CardMarqueeBackground } from "@/components/CardMarqueeBackground";
import { InviteBanner } from "@/components/InviteBanner";
import { AnnouncementBanners } from "@/components/AnnouncementBanners";
import { DashboardDecks } from "@/components/DashboardDecks";
import { DashboardCubes } from "@/components/DashboardCubes";
import { Cluster, Stack } from "@/components/layout";
import styles from "./page.module.css";

// Anonymous visitors get the one-screen landing over the card marquee; a signed-in
// user gets their dashboard — their latest decks and cubes, a link to their public
// profile, and any invites waiting. This is the root, replacing the old redirect to a
// global cube list.
export default function Home() {
  const { me } = useSession();

  if (me === undefined) return <main className="container" aria-hidden />;
  if (me) return <Dashboard me={me} />;

  return (
    <>
      {/* Outside .landing, so none of its translucent washes reach the banner, and
          positioned above the marquee, like the nav. This tree only mounts once the
          session reads signed out, so a sign-out refetches for that audience. */}
      <AnnouncementBanners key="anon" locations={["home"]} />
      <main className="landing">
        <CardMarqueeBackground />
        <section className="landing-hero">
          <h1 className="landing-title">FullControlMTG Deckbuilder</h1>
          <p className="landing-tagline">
            Build, file, and share your Magic: The Gathering decks — on their own or in collections like your cube.
          </p>
          {/* Sign in lives in the header; the page's one action is a quiet way in. */}
          <Link href="/explore" className="landing-explore">
            Explore →
          </Link>
        </section>
      </main>
    </>
  );
}

// The signed-in home: a link to your public profile, your latest decks and cubes, and
// any pending invites. Creating a deck or collection lives on its own page, reached
// from the account menu.
function Dashboard({ me }: { me: PublicUser }) {
  const [decks, setDecks] = useState<DecklistListItem[] | null>(null);
  const [cubes, setCubes] = useState<UserCube[] | null>(null);

  // A failed read — a 501 from a route still stubbed included — comes back null and
  // renders as an empty section rather than an error.
  // Keyed on the id and username, not the session object, which the provider's polling
  // replaces.
  const myId = me.id;
  const myUsername = me.username;
  useEffect(() => {
    listDecklists({ user: myId, sort: "updated", limit: 10 }).then((ds) => setDecks(ds ?? []));
    listUserCubes(myUsername, 5).then((cs) => setCubes(cs ?? []));
  }, [myId, myUsername]);

  return (
    <>
      {/* Keyed on the account, so a different sign-in refetches for its audience. */}
      <AnnouncementBanners key={myId} locations={["dashboard"]} />
      <Stack as="main" className="container" gap="lg">
        <Cluster justify="between" align="baseline">
          <h1 className={styles.title}>Welcome, {me.display_name || me.username}</h1>
          <Link href={`/${me.username}`} className="tap-target">
            View your public profile
          </Link>
        </Cluster>

        <InviteBanner />

        <DashboardDecks decks={decks} username={me.username} />
        <DashboardCubes cubes={cubes} username={me.username} />
      </Stack>
    </>
  );
}
