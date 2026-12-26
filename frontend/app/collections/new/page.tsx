"use client";

import Link from "next/link";
import { parseCollectionType } from "@/lib/collections";
import { useSession } from "@/components/SessionProvider";
import { CollectionForm } from "@/components/CollectionForm";

// /collections/new — where a collection (today, a cube) is created; it mirrors
// /decks/new. ?type=<key> preselects a type, falling back to the default.
export default function NewCollectionPage({
  searchParams,
}: {
  searchParams: { type?: string | string[] };
}) {
  const { me } = useSession();
  const type = parseCollectionType(searchParams.type);

  if (me === undefined) {
    return <main className="container">Loading…</main>;
  }
  if (me === null) {
    return (
      <main className="container">
        You need to <Link href="/login">sign in</Link> to create a collection.
      </main>
    );
  }

  return (
    <main className="container" style={{ maxWidth: 760 }}>
      <h2 style={{ marginTop: 0 }}>New collection</h2>
      <CollectionForm me={me} initialType={type} />
    </main>
  );
}
