"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  apiGetOptional,
  createDecklist,
  type DecklistCreate,
  type DecklistDetail,
  type PublicUser,
  type Today,
} from "@/lib/api";
import type { Archetype } from "@/lib/decklist";
import { DEFAULT_FORMAT } from "@/lib/formats";
import { DeckForm, type DeckFormSubmit } from "@/components/DeckForm";
import { PageHeader, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

// /decks/new — a deck is standalone unless the user files it under collections;
// ?collection=<id> preselects one (the cube pages link here with it).
export default function NewDeckPage({
  searchParams,
}: {
  searchParams: { collection?: string | string[] };
}) {
  const router = useRouter();
  const pre = searchParams.collection;
  const preselected = (Array.isArray(pre) ? pre : pre ? [pre] : []).filter(Boolean);
  const [me, setMe] = useState<PublicUser | null | undefined>(undefined);
  const [today, setToday] = useState<string | undefined>(undefined);

  useEffect(() => {
    Promise.all([
      apiGetOptional<PublicUser>("/auth/me", 0),
      apiGetOptional<Today>("/today", 0),
    ]).then(([u, t]) => {
      setToday(t?.date ?? "");
      setMe(u);
    });
  }, []);

  async function submit({ values: v, canAssign }: DeckFormSubmit) {
    const body: DecklistCreate = {
      name: v.name,
      decklist_raw: v.raw,
      format: v.format,
      // "" (the field hidden or cleared) stores no date.
      played_at: v.playedAt,
      collection_ids: v.collectionIds,
      is_public: v.isPublic,
    };
    if (v.archetype) body.archetype = v.archetype as Archetype;
    if (canAssign && v.userId) body.user_id = v.userId;
    if (v.featuredNames.length > 0) body.featured_card_names = v.featuredNames;
    if (v.description.trim()) body.description = v.description;
    if (v.primer.trim()) body.primer = v.primer;
    const w = parseInt(v.wins, 10) || 0;
    const l = parseInt(v.losses, 10) || 0;
    if (w || l) {
      body.wins = w;
      body.losses = l;
    }
    return createDecklist(body);
  }

  function saved(detail: DecklistDetail) {
    router.push(`/decks/${detail.decklist.id}`);
  }

  if (me === undefined || today === undefined) {
    return <main className="container">Loading…</main>;
  }
  if (me === null) {
    return (
      <main className="container">
        You need to <Link href="/login">sign in</Link> to upload a deck.
      </main>
    );
  }

  return (
    <Stack as="main" className={cx("container", styles.page)}>
      <PageHeader title="New deck" />
      <DeckForm
        mode="create"
        me={me}
        initial={{
          name: "",
          archetype: "",
          format: DEFAULT_FORMAT,
          status: "active",
          playedAt: today,
          raw: "",
          userId: me.id,
          collectionIds: preselected,
          isPublic: true,
          wins: "",
          losses: "",
          featuredNames: [],
          description: "",
          primer: "",
        }}
        submitLabel="Create deck"
        busyLabel="Creating…"
        onSubmit={submit}
        onSaved={saved}
      />
    </Stack>
  );
}
