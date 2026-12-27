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

// Anonymous visitors get the marketing landing; a signed-in user gets their dashboard —
// their latest decks and cubes, a link to their public profile, and any invites
// waiting. This is the root, replacing the old redirect to a global cube list.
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
        {/* One marquee for the whole page, not one per section: it is viewport-pinned,
            so every panel below scrolls over the same continuous drift. */}
        <CardMarqueeBackground />
        <section className="landing-hero">
          <div className="landing-hero-inner">
            <h1 className="landing-title">
              FullControlMTG Deckbuilder
            </h1>
            <p className="landing-tagline">
              Build, file, and share your Magic: The Gathering decks — on their own or in collections like your cube.
            </p>
            <div className="landing-cta">
              <Link href="/login" className="button">
                Sign in
              </Link>
            </div>
            <div className="landing-hero-hint" aria-hidden>
              <span>Scroll</span>
              <span className="landing-hero-hint-arrow">↓</span>
            </div>
          </div>
        </section>

        <LandingFeature
          icon="🃏"
          title="Build Your Decks"
          body="Paste a decklist and every card resolves against Scryfall, with its printing, casting cost, and colors. Decks are yours: keep them standalone, or file them under any collection you belong to."
          variant="a"
        />
        <LandingFeature
          icon="📊"
          title="Organize Them in Cubes"
          body="A cube is one kind of collection: a shared card pool your group drafts from. Decks filed under a cube are checked against its pool, and the cube's stats show color share, card popularity, and what gets played together."
          variant="b"
        />
        <LandingFeature
          icon="👥"
          title="Share What You Build"
          body="Every player gets a public profile with their pinned decks and cubes. Make a deck or cube public for anyone to see, or keep it private to yourself and your cube's members."
          variant="c"
        />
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
      <main className="container">
        <div style={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", flexWrap: "wrap", gap: "0.5rem 1rem" }}>
          <h1 style={{ margin: 0 }}>Welcome, {me.display_name || me.username}</h1>
          <Link href={`/${me.username}`} className="tap-target">
            View your public profile
          </Link>
        </div>

        <InviteBanner />

        <DashboardDecks decks={decks} username={me.username} />
        <DashboardCubes cubes={cubes} username={me.username} />
      </main>
    </>
  );
}

interface LandingFeatureProps {
  icon: string;
  title: string;
  body: string;
  variant: "a" | "b" | "c";
}

// A parallax section, in three planes: the page-wide marquee behind everything
// (pinned, so it never moves), this section's colour wash (scrolls at page
// speed), and the caption (sticky, so it holds still while its wash travels
// under it and then releases when the next section arrives).
function LandingFeature({ icon, title, body, variant }: LandingFeatureProps) {
  return (
    <section className={`landing-feature landing-feature-${variant}`}>
      <div className="landing-feature-bg" aria-hidden />
      <div className="landing-feature-inner">
        <div className="landing-feature-icon" aria-hidden>
          {icon}
        </div>
        <h2 className="landing-feature-title">{title}</h2>
        <p className="landing-feature-body">{body}</p>
      </div>
    </section>
  );
}
