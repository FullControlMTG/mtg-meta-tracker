"use client";

import Link from "next/link";
import { parseCollectionType } from "@/lib/collections";
import { useSession } from "@/components/SessionProvider";
import { CollectionForm } from "@/components/CollectionForm";
import { PageHeader, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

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
    <Stack as="main" className={cx("container", styles.page)}>
      <PageHeader title="New collection" />
      <CollectionForm me={me} initialType={type} />
    </Stack>
  );
}
