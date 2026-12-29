"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  apiDelete,
  apiGetOptional,
  apiPatch,
  getDecklist,
  type DecklistDetail,
  type PublicUser,
} from "@/lib/api";
import { isoDay } from "@/lib/format";
import { DEFAULT_FORMAT, isKnownFormat } from "@/lib/formats";
import { DeckForm, type DeckFormSubmit } from "@/components/DeckForm";
import { Cluster, Field, PageHeader, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

export default function EditDeckPage({ params }: { params: { deckId: string } }) {
  const router = useRouter();
  const deckId = params.deckId;
  const deckPath = `/decks/${deckId}`;

  const [me, setMe] = useState<PublicUser | null | undefined>(undefined);
  // The deck as first loaded: it seeds the form, which then owns the fields.
  const [detail, setDetail] = useState<DecklistDetail | null | undefined>(undefined);

  // Record fields.
  const [wins, setWins] = useState("");
  const [losses, setLosses] = useState("");
  // Opt-in, seeded from whether the deck already has a record. Unchecking only hides
  // the inputs: the stored W/L is kept, and zeroing it means saving 0–0.
  const [trackRecord, setTrackRecord] = useState(false);
  const [recErr, setRecErr] = useState<string | null>(null);
  const [recBusy, setRecBusy] = useState(false);
  const [recMsg, setRecMsg] = useState<string | null>(null);

  // Delete.
  const [delErr, setDelErr] = useState<string | null>(null);
  const [delBusy, setDelBusy] = useState(false);

  useEffect(() => {
    Promise.all([apiGetOptional<PublicUser>("/auth/me", 0), getDecklist(deckId)]).then(
      ([u, dd]) => {
        if (dd) {
          const d = dd.decklist;
          if (d.games_played > 0 || d.wins || d.losses) {
            setWins(String(d.wins));
            setLosses(String(d.losses));
            setTrackRecord(true);
          }
        }
        setMe(u);
        setDetail(dd);
      },
    );
  }, [deckId]);

  async function saveDeck({ values: v, canAssign }: DeckFormSubmit) {
    // archetype "" is the form's "none", which clears the tag server-side.
    const body: Record<string, unknown> = {
      name: v.name,
      archetype: v.archetype,
      status: v.status,
      played_at: v.playedAt,
      decklist_raw: v.raw,
      collection_ids: v.collectionIds,
    };
    // An off-list format can only still be selected if it's the stored one, untouched;
    // leaving it out keeps it, where sending it would be rejected.
    if (isKnownFormat(v.format)) body.format = v.format;
    if (canAssign && v.userId) body.user_id = v.userId;
    // Sent only when changed, so a save that didn't touch them can't fail on them;
    // [] clears them.
    if (!sameNames(v.featuredNames, featuredNames(detail))) {
      body.featured_card_names = v.featuredNames;
    }
    // Sent only when changed too: setting either one makes the server re-resolve the
    // deck's card references, which can mean Scryfall calls. Omitted keeps the stored
    // value; "" clears it.
    if (v.description !== (detail?.decklist.description ?? "")) {
      body.description = v.description;
    }
    if (v.primer !== (detail?.decklist.primer ?? "")) body.primer = v.primer;
    return apiPatch<DecklistDetail>(`/decklists/${deckId}`, body);
  }

  async function saveRecord(e: React.FormEvent) {
    e.preventDefault();
    setRecBusy(true);
    setRecErr(null);
    setRecMsg(null);
    try {
      const w = parseInt(wins, 10) || 0;
      const l = parseInt(losses, 10) || 0;
      await apiPatch<DecklistDetail>(`/decklists/${deckId}/record`, { wins: w, losses: l });
      setRecMsg("Record saved.");
      router.refresh();
    } catch (e) {
      setRecErr(String(e instanceof Error ? e.message : e));
    } finally {
      setRecBusy(false);
    }
  }

  async function deleteDeck() {
    const deckName = detail?.decklist.name ?? "this deck";
    if (!window.confirm(`Delete "${deckName}"? Its record and card list go with it. This cannot be undone.`)) {
      return;
    }
    setDelBusy(true);
    setDelErr(null);
    try {
      await apiDelete(`/decklists/${deckId}`);
      router.push(me ? `/${encodeURIComponent(me.username)}/decks` : "/");
    } catch (e) {
      setDelErr(String(e instanceof Error ? e.message : e));
      setDelBusy(false);
    }
  }

  if (me === undefined || detail === undefined) {
    return <main className="container">Loading…</main>;
  }
  if (detail === null) {
    return (
      <main className="container">
        Deck not found. <Link href="/">Back home</Link>.
      </main>
    );
  }
  // Mirrors the backend's CanMutateOwned: the owner, or any admin.
  if (!me || (me.id !== detail.decklist.user_id && me.role !== "admin")) {
    return (
      <main className="container">
        You are not allowed to edit this deck. <Link href={deckPath}>View deck</Link>.
      </main>
    );
  }

  const d = detail.decklist;
  // A record belongs to a deck filed under a collection; a standalone deck's stored
  // W/L stays hidden until it is filed again. Uses the saved collections, not the
  // form's unsaved selection.
  const filed = (detail.collections ?? []).length > 0;
  return (
    <Stack as="main" className={cx("container", styles.page)}>
      <Stack gap="xs">
        <p className={cx("muted", styles.back)}>
          <Link href={deckPath}>← {d.name}</Link>
        </p>
        <PageHeader title="Edit deck" />
      </Stack>

      <DeckForm
        mode="edit"
        deckId={deckId}
        me={me}
        initialOwner={detail.user}
        currentCollections={detail.collections}
        initial={{
          name: d.name,
          archetype: d.archetype ?? "",
          // Always set once the format migration has run; older servers may omit it.
          format: d.format || DEFAULT_FORMAT,
          status: d.status,
          // An undated deck starts empty, and stays empty if it gains a collection or
          // turns Limited here: a date is never invented for it.
          playedAt: isoDay(d.played_at),
          raw: d.decklist_raw,
          userId: d.user_id,
          collectionIds: (detail.collections ?? []).map((c) => c.id),
          isPublic: d.is_public,
          wins: "",
          losses: "",
          featuredNames: featuredNames(detail),
          description: d.description ?? "",
          primer: d.primer ?? "",
        }}
        submitLabel="Save deck"
        busyLabel="Saving…"
        onSubmit={saveDeck}
        onSaved={() => router.push(deckPath)}
      />

      {filed && (
        <form onSubmit={saveRecord} className="card" id="record">
          <Stack>
            <h3>Record</h3>
            <label className="form-check">
              <input
                type="checkbox"
                checked={trackRecord}
                onChange={(e) => setTrackRecord(e.target.checked)}
              />
              Track record
            </label>

            {trackRecord && (
              <>
                <Cluster gap="md" align="start">
                  <Field label="Wins" htmlFor="record-wins">
                    <input
                      id="record-wins"
                      className={styles.count}
                      type="number"
                      min={0}
                      value={wins}
                      onChange={(e) => setWins(e.target.value)}
                    />
                  </Field>
                  <Field label="Losses" htmlFor="record-losses">
                    <input
                      id="record-losses"
                      className={styles.count}
                      type="number"
                      min={0}
                      value={losses}
                      onChange={(e) => setLosses(e.target.value)}
                    />
                  </Field>
                </Cluster>

                {recErr && <p className={styles.error}>{recErr}</p>}
                {recMsg && <p className="muted">{recMsg}</p>}

                <div>
                  <button className="button" disabled={recBusy}>
                    {recBusy ? "Saving…" : "Save record"}
                  </button>
                </div>
              </>
            )}
          </Stack>
        </form>
      )}

      <Stack className="card">
        <Stack gap="sm">
          <h3>Danger zone</h3>
          <p className={cx("muted", styles.small)}>
            Deleting removes the deck, its card list, and its win/loss record for good. To take
            it out of circulation without losing it, set its status to archived instead.
          </p>
        </Stack>

        {delErr && <p className={styles.error}>{delErr}</p>}

        <div>
          <button
            type="button"
            className={cx("button", styles.danger)}
            onClick={deleteDeck}
            disabled={delBusy}
          >
            {delBusy ? "Deleting…" : "Delete deck"}
          </button>
        </div>
      </Stack>
    </Stack>
  );
}

// The deck's saved picks, by the names its list wrote, in pick order.
function featuredNames(detail: DecklistDetail | null | undefined): string[] {
  return (detail?.featured_cards ?? []).map((c) => c.name);
}

function sameNames(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((n, i) => n === b[i]);
}
