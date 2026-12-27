"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { InviteList } from "@/components/InviteList";
import { NotificationList } from "@/components/NotificationList";

// Reached from the account menu: pending cube invites, then system messages. One h1 for
// the page; each list is a section with a .section-head over its card.
export default function InboxPage() {
  const { me } = useSession();
  const router = useRouter();

  useEffect(() => {
    if (me === null) router.replace("/login");
  }, [me, router]);

  if (!me) return <main className="container">Loading…</main>;

  return (
    <>
      <SessionAnnouncementBanners locations={["inbox"]} />
      <main className="container" style={{ maxWidth: 640 }}>
        <h1>Inbox</h1>

        <section style={{ marginTop: "1.5rem" }}>
          <div className="section-head">
            <h2 className="section-title">Invites</h2>
          </div>
          <div className="card">
            <InviteList />
          </div>
        </section>

        <section style={{ marginTop: "2rem" }}>
          <NotificationList heading={<h2 className="section-title">Messages</h2>} />
        </section>
      </main>
    </>
  );
}
