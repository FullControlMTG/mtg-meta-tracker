import { notFound } from "next/navigation";

// Catches every URL of two or more segments that no other route matches, so it
// 404s inside the app's route tree. Left to Next's built-in /_not-found, the
// mount-time router.refresh() in SessionProvider can't apply the tree it gets
// back, falls back to a full reload and loops. Static segments (`cubes`, `decks`)
// and the afterFiles /api rewrite still win over this route. It must never fetch.
export default function UnknownPath() {
  notFound();
}
