"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  apiGetOptional,
  createDecklist,
  type DecklistCreate,
  type PublicUser,
  type Today,
} from "@/lib/api";
import type { Archetype } from "@/lib/decklist";
import { DeckForm, type DeckFormSubmit } from "@/components/DeckForm";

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
      played_at: v.playedAt,
      collection_ids: v.collectionIds,
      is_public: v.isPublic,
    };
    if (v.archetype) body.archetype = v.archetype as Archetype;
    if (canAssign && v.userId) body.user_id = v.userId;
    const w = parseInt(v.wins, 10) || 0;
    const l = parseInt(v.losses, 10) || 0;
    if (w || l) {
      body.wins = w;
      body.losses = l;
    }
    const detail = await createDecklist(body);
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
    <main className="container" style={{ maxWidth: 760 }}>
      <h2 style={{ marginTop: 0 }}>New deck</h2>
      <DeckForm
        mode="create"
        me={me}
        initial={{
          name: "",
          archetype: "",
          status: "active",
          playedAt: today,
          raw: "",
          userId: me.id,
          collectionIds: preselected,
          isPublic: true,
          wins: "",
          losses: "",
        }}
        submitLabel="Create deck"
        busyLabel="Creating…"
        onSubmit={submit}
      />
      <p className="muted" style={{ marginTop: "1rem", fontSize: "0.85rem" }}>
        Leave the record blank if you haven&apos;t played yet — you can add it later from the deck
        page.
      </p>
    </main>
  );
}
