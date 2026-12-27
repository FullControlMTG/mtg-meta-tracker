"use client";

import { useEffect, useState } from "react";
import { listVisibleAnnouncements, type VisibleAnnouncement } from "@/lib/api";
import { isDismissed } from "@/lib/announcements";
import { AnnouncementBanner } from "@/components/AnnouncementBanner";

// The root page's banner stack, in the API's order. Nothing renders while it loads or
// when the list is empty, so the page looks exactly as it did without banners. The
// caller keys it on the session, so signing in or out refetches for the new audience.
export function AnnouncementBanners() {
  const [items, setItems] = useState<VisibleAnnouncement[]>([]);

  useEffect(() => {
    let live = true;
    listVisibleAnnouncements().then((list) => {
      if (live) setItems(list.filter((a) => !isDismissed(a)));
    });
    return () => {
      live = false;
    };
  }, []);

  if (items.length === 0) return null;

  return (
    <div className="announcement-banners">
      {items.map((a) => (
        <AnnouncementBanner
          key={`${a.id}:${a.revision}`}
          announcement={a}
          onDismiss={() => setItems((cur) => cur.filter((x) => x.id !== a.id))}
        />
      ))}
    </div>
  );
}
