import { redirect } from "next/navigation";

// Deck editing moved to /decks/<id>/edit, which is no longer scoped to one cube.
export default function CubeEditDeckRedirect({ params }: { params: { deckId: string } }) {
  redirect(`/decks/${encodeURIComponent(params.deckId)}/edit`);
}
