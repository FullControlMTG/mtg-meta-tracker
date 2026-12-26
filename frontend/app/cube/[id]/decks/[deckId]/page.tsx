import { redirect } from "next/navigation";

// Deck pages are first-party at /decks/<id> now; a deck can sit in several cubes, or
// none, so the cube in this URL says nothing about it. next.config.mjs redirects this
// path before the cube layout renders — the layout 404s a visitor who can't read the
// cube, which would hide a deck they can read — and this is the fallback behind it.
export default function LegacyCubeDeckPage({ params }: { params: { deckId: string } }) {
  redirect(`/decks/${encodeURIComponent(params.deckId)}`);
}
