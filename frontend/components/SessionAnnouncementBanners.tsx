"use client";

import type { AnnouncementLocation } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { AnnouncementBanners } from "@/components/AnnouncementBanners";

// The banner stack for a page that doesn't read the session itself (server pages
// included). Keyed on the account, as `/` keys its own, so signing in or out
// refetches for the new audience. Nothing renders until the session has loaded, so a
// signed-in visitor never fetches (or flashes) the signed-out set first.
export function SessionAnnouncementBanners({
  locations,
}: {
  locations: AnnouncementLocation[];
}) {
  const { me } = useSession();
  if (me === undefined) return null;
  return <AnnouncementBanners key={me?.id ?? "anon"} locations={locations} />;
}
