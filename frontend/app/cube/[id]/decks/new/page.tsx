import { redirect } from "next/navigation";

// Deck creation moved to /decks/new; a cube's "new deck" link files it there.
export default function CubeNewDeckRedirect({ params }: { params: { id: string } }) {
  redirect(`/decks/new?collection=${encodeURIComponent(params.id)}`);
}
