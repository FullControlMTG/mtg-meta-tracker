"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { InviteList } from "@/components/InviteList";
import { NotificationList } from "@/components/NotificationList";
import { Stack } from "@/components/layout";
import styles from "./page.module.css";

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
      <Stack as="main" gap="lg" className={`container ${styles.page}`}>
        <h1>Inbox</h1>

        <Stack as="section" gap="sm">
          <div className="section-head">
            <h2 className="section-title">Invites</h2>
          </div>
          <div className="card">
            <InviteList />
          </div>
        </Stack>

        <Stack as="section" gap="sm">
          <NotificationList heading={<h2 className="section-title">Messages</h2>} />
        </Stack>
      </Stack>
    </>
  );
}
