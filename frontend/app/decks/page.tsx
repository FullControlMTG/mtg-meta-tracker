"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";

// /decks has no list of its own: a signed-in user's decks live at /<username>/decks.
// This resolves on the client because a server-side /auth/me 401 is turned into a
// redirect to the landing by lib/api, and a signed-out visitor belongs at /login.
export default function DecksIndex() {
  const { me } = useSession();
  const router = useRouter();

  useEffect(() => {
    if (me === undefined) return;
    router.replace(me ? `/${encodeURIComponent(me.username)}/decks` : "/login");
  }, [me, router]);

  return (
    <>
      <SessionAnnouncementBanners locations={["deck_pages"]} />
      <main className="container" />
    </>
  );
}
