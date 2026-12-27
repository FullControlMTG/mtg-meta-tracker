"use client";

import { useEffect, useState } from "react";
import {
  listVisibleAnnouncements,
  type AnnouncementLocation,
  type VisibleAnnouncement,
} from "@/lib/api";
import { isDismissed } from "@/lib/announcements";
import { AnnouncementBanner } from "@/components/AnnouncementBanner";

// A page's banner stack, in the API's order. `locations` are every page type the page
// counts as. Nothing renders while it loads or when the list is empty, so the page looks
// exactly as it did without banners. The caller keys it on the session, so signing in
// or out refetches for the new audience.
export function AnnouncementBanners({
  locations,
}: {
  locations: AnnouncementLocation[];
}) {
  const [items, setItems] = useState<VisibleAnnouncement[]>([]);
  // Callers pass a fresh array literal each render; refetch only when the values move.
  const key = locations.join(",");

  useEffect(() => {
    let live = true;
    const asked = (key ? key.split(",") : []) as AnnouncementLocation[];
    listVisibleAnnouncements(asked).then((list) => {
      if (live) setItems(list.filter((a) => !isDismissed(a)));
    });
    return () => {
      live = false;
    };
  }, [key]);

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
