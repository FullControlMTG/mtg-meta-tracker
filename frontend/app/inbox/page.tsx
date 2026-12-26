"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useSession } from "@/components/SessionProvider";
import { InviteList } from "@/components/InviteList";
import { NotificationList } from "@/components/NotificationList";

// Reached from the account menu: pending cube invites, then system messages.
export default function InboxPage() {
  const { me } = useSession();
  const router = useRouter();

  useEffect(() => {
    if (me === null) router.replace("/login");
  }, [me, router]);

  if (!me) return <main className="container">Loading…</main>;

  return (
    <main className="container" style={{ maxWidth: 640 }}>
      <h1>Inbox</h1>

      <h2>Invites</h2>
      <p className="muted" style={{ marginTop: "-0.5rem" }}>
        Cubes you&apos;ve been invited to. Accepting adds you as a member.
      </p>
      <div className="card" style={{ marginTop: "1rem" }}>
        <InviteList />
      </div>

      <h2 style={{ marginTop: "2rem" }}>Messages</h2>
      <div className="card" style={{ marginTop: "1rem" }}>
        <NotificationList />
      </div>
    </main>
  );
}
