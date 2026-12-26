"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import {
  apiGetOptional,
  apiPost,
  createCube as postCube,
  listDecklists,
  listUserCubes,
  type DecklistListItem,
  type PublicUser,
  type UserCube,
} from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { useSession } from "@/components/SessionProvider";
import { CardMarqueeBackground } from "@/components/CardMarqueeBackground";
import { InviteBanner } from "@/components/InviteBanner";
import { UserSearch, MemberRow } from "@/components/UserSearch";
import { DashboardDecks } from "@/components/DashboardDecks";
import { DashboardCubes } from "@/components/DashboardCubes";

// Anonymous visitors get the marketing landing; a signed-in user gets their dashboard —
// their latest decks and cubes, a link to their public profile, and any invites
// waiting. This is the root, replacing the old redirect to a global cube list.
export default function Home() {
  const { me } = useSession();

  if (me === undefined) return <main className="container" aria-hidden />;
  if (me) return <Dashboard />;

  return (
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
            <p className="muted" style={{ marginTop: "0.75rem", fontSize: "0.85rem" }}>
              No account? Ask an admin to create one for you.
            </p>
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
  );
}

// The signed-in home: a link to your public profile, your latest decks and cubes, any
// pending invites, and a way to spin up a new cube (you own what you create).
function Dashboard() {
  const router = useRouter();
  const { me } = useSession();
  const [decks, setDecks] = useState<DecklistListItem[] | null>(null);
  const [cubes, setCubes] = useState<UserCube[] | null>(null);
  // Everyone but the caller, for the "invite on create" picker. Usernames aren't secret,
  // and the playgroup is small, so listing them is fine.
  const [others, setOthers] = useState<PublicUser[]>([]);
  const [invitees, setInvitees] = useState<string[]>([]);
  const [newName, setNewName] = useState("");
  const [isPublic, setIsPublic] = useState(true);
  const [creating, setCreating] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  // A failed read — a 501 from a route still stubbed included — comes back null and
  // renders as an empty section rather than an error.
  // Keyed on the id and username, not the session object, which the provider's polling
  // replaces.
  const myId = me?.id;
  const myUsername = me?.username;
  useEffect(() => {
    if (!myId || !myUsername) return;
    listDecklists({ user: myId, sort: "updated", limit: 10 }).then((ds) => setDecks(ds ?? []));
    listUserCubes(myUsername, 5).then((cs) => setCubes(cs ?? []));
    apiGetOptional<PublicUser[]>("/users", 0).then((us) =>
      setOthers((us ?? []).filter((u) => u.id !== myId)),
    );
  }, [myId, myUsername]);

  function removeInvitee(id: string) {
    setInvitees((prev) => prev.filter((x) => x !== id));
  }

  // Candidates the search offers (everyone not already picked) and the picked users
  // themselves, resolved back to full records for the list below.
  const candidates = others.filter((u) => !invitees.includes(u.id));
  const selectedUsers = invitees
    .map((id) => others.find((u) => u.id === id))
    .filter((u): u is PublicUser => u != null);

  async function createCube(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setCreating(true);
    try {
      // The cube starts empty; its Manage page is where you paste a list. Fire off the
      // chosen invites, then land on Manage so the owner can finish setup.
      const view = await postCube({ name: newName.trim(), is_public: isPublic });
      const chosen = others.filter((u) => invitees.includes(u.id));
      await Promise.all(
        chosen.map((u) => apiPost(`/cubes/${view.cube.id}/invites`, { username: u.username })),
      );
      router.push(cubePath(view.cube.id, "/manage"));
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
      setCreating(false);
    }
  }

  if (!me) return null;

  return (
    <main className="container">
      <div style={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", flexWrap: "wrap", gap: "0.5rem 1rem" }}>
        <h1 style={{ margin: 0 }}>Welcome, {me.display_name || me.username}</h1>
        <Link href={`/${me.username}`}>View your public profile</Link>
      </div>

      <InviteBanner />

      <DashboardDecks decks={decks} username={me.username} />
      <DashboardCubes cubes={cubes} username={me.username} createHref={`#${NEW_CUBE_ID}`} />

      <form id={NEW_CUBE_ID} onSubmit={createCube} className="card" style={{ marginTop: "1.5rem", maxWidth: 460 }}>
        <h2 style={{ marginTop: 0 }}>New cube</h2>
        <label htmlFor="cubename">Name</label>
        <input id="cubename" value={newName} onChange={(e) => setNewName(e.target.value)} required />

        {others.length > 0 && (
          <>
            <label style={{ marginTop: "0.75rem" }}>Invite members (optional)</label>
            <UserSearch
              users={candidates}
              onSelect={(u) => setInvitees((prev) => [...prev, u.id])}
              placeholder="Search users to invite…"
            />
            {selectedUsers.length > 0 && (
              <div style={{ marginTop: "0.5rem" }}>
                {selectedUsers.map((u) => (
                  <MemberRow key={u.id} user={u} onRemove={() => removeInvitee(u.id)} />
                ))}
              </div>
            )}
            <p className="muted" style={{ margin: "0.35rem 0 0", fontSize: "0.8rem" }}>
              They&apos;ll get an invite to accept. You can add or remove members later from Manage cube.
            </p>
          </>
        )}

        <label style={{ marginTop: "0.75rem", display: "flex", alignItems: "center", gap: "0.4rem" }}>
          <input type="checkbox" style={{ width: "auto", margin: 0 }} checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} />
          Public
        </label>
        <p className="muted" style={{ margin: "0.2rem 0 0", fontSize: "0.8rem" }}>
          Anyone can view a public cube. A private one is visible to its members only.
        </p>

        {err && <p style={{ color: "var(--bad)", marginTop: "0.5rem" }}>{err}</p>}
        <button className="button" style={{ marginTop: "0.75rem" }} disabled={creating || newName.trim() === ""}>
          {creating ? "Creating…" : "Create cube"}
        </button>
      </form>
    </main>
  );
}

// The create-cube form's anchor, which the empty cubes section links to.
const NEW_CUBE_ID = "new-cube";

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
