"use client";

import Link from "next/link";
import { useSession } from "@/components/SessionProvider";

// Renders edit affordances on the (server-rendered) deck detail page for whoever
// may mutate the deck. A fragment, not a row: each link is an item in the page's
// action bar, which owns the spacing and the wrapping. Gates client-side on
// owner-or-admin, mirroring the backend's CanMutateOwned.
export function OwnerActions({
  deckId,
  ownerId,
  gamesPlayed,
  inCollection,
}: {
  deckId: string;
  ownerId: string;
  gamesPlayed: number;
  // Filed under at least one collection. Only those decks take a record.
  inCollection: boolean;
}) {
  const { me } = useSession();

  if (!me || (me.id !== ownerId && me.role !== "admin")) return null;

  const edit = `/decks/${deckId}/edit`;
  return (
    <>
      <Link href={edit} className="button">
        Edit deck
      </Link>
      {inCollection && gamesPlayed === 0 && (
        <Link href={`${edit}#record`} className="muted tap-target">
          + Add a win/loss record
        </Link>
      )}
    </>
  );
}
