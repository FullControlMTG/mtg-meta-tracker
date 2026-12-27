"use client";

import { usePathname } from "next/navigation";
import type { AnnouncementLocation } from "@/lib/api";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";

// Which location values a path inside /cube/[id] counts as, or null for the deck
// forms, which show no banners. The cube layout is the only placement for every cube
// tab, so a cube deck page asks for both values here rather than placing its own
// stack, and a banner targeting both renders once.
function cubeLocations(pathname: string): AnnouncementLocation[] | null {
  const deck = pathname.match(/^\/cube\/[^/]+\/decks\/([^/]+)(\/[^/]+)?\/?$/);
  if (!deck) return ["cube_pages"];
  if (deck[1] === "new" || deck[2] === "/edit") return null;
  return ["cube_pages", "deck_pages"];
}

export function CubeAnnouncementBanners() {
  const locations = cubeLocations(usePathname());
  if (!locations) return null;
  return <SessionAnnouncementBanners locations={locations} />;
}
