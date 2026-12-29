"use client";

import { useEffect, useRef, useState } from "react";
import {
  apiGetOptional,
  apiGetNoStore,
  apiPost,
  apiPatch,
  isApiError,
  type CubeCard,
  type CubeView,
  type CubeSyncStatus,
  type CubeUpdate,
} from "@/lib/api";
import { cx } from "@/lib/cx";
import { FeatureCardPicker, type FeatureCardOption } from "@/components/FeatureCardPicker";
import { Cluster, Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import { SyncProgress, isActive } from "./SyncProgress";
import styles from "./manage.module.css";

// The cube's details, card list and feature cards, saved together, then the pool sync
// the save starts.
export function SettingsSection({ cubeId, onSaved }: { cubeId: string; onSaved: () => void }) {
  const [name, setName] = useState("");
  const [moxfieldUrl, setMoxfieldUrl] = useState("");
  const [description, setDescription] = useState("");
  const [cardList, setCardList] = useState("");
  const [featured, setFeatured] = useState<string[]>([]);
  // The picks as last saved, so a save sends featured_card_ids only when they changed.
  const [savedFeatured, setSavedFeatured] = useState<string[]>([]);
  const [poolOptions, setPoolOptions] = useState<FeatureCardOption[]>([]);
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<CubeSyncStatus | undefined>();
  const timer = useRef<ReturnType<typeof setInterval>>();

  useEffect(() => {
    apiGetOptional<CubeView>(`/cubes/${cubeId}`).then((v) => {
      if (!v) return;
      setName(v.cube.name);
      setMoxfieldUrl(v.cube.moxfield_public_id ?? "");
      setDescription(v.cube.description ?? "");
      setCardList(v.cube.card_list ?? "");
      setFeatured(v.cube.featured_card_ids);
      setSavedFeatured(v.cube.featured_card_ids);
    });
    loadPool();
    return () => clearInterval(timer.current);
  }, [cubeId]);

  // Feature-card options are the active pool as synced, not the textarea: the server
  // accepts only active pool cards, and an edited list reaches the pool on its sync.
  function loadPool() {
    apiGetOptional<CubeCard[]>(`/cubes/${cubeId}/cards`).then((cs) =>
      setPoolOptions((cs ?? []).map((c) => ({ value: c.card_id, label: c.card_name }))),
    );
  }

  // A finished sync may have changed the pool and dropped picks that left it, so
  // reload both rather than offer, or resend, cards that are gone.
  function reloadAfterSync() {
    loadPool();
    apiGetOptional<CubeView>(`/cubes/${cubeId}`).then((v) => {
      if (!v) return;
      setFeatured(v.cube.featured_card_ids);
      setSavedFeatured(v.cube.featured_card_ids);
    });
  }

  function poll() {
    clearInterval(timer.current);
    const run = async () => {
      try {
        const s = await apiGetNoStore<CubeSyncStatus>(`/cubes/${cubeId}/sync-status`);
        setProgress(s);
        if (s.status === "done" || s.status === "failed" || s.status === "none") {
          clearInterval(timer.current);
          if (s.status === "done") reloadAfterSync();
        }
      } catch {
        /* transient; keep polling */
      }
    };
    timer.current = setInterval(run, 1500);
    void run();
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      const hadList = cardList.trim() !== "";
      const body: CubeUpdate = {
        name,
        moxfield_url: moxfieldUrl,
        description,
        card_list: cardList,
      };
      const featuredChanged = featured.join() !== savedFeatured.join();
      if (featuredChanged) body.featured_card_ids = featured;
      const saved = await apiPatch<CubeView>(`/cubes/${cubeId}`, body);
      setSavedFeatured(saved.cube.featured_card_ids);
      if (hadList) poll();
      onSaved();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  }

  const featuredErr = featuredError(err);

  async function sync() {
    setErr(null);
    setProgress({ status: "queued" });
    try {
      await apiPost(`/cubes/${cubeId}/sync`);
    } catch (e) {
      setErr(e);
      setProgress(undefined);
      return;
    }
    poll();
  }

  return (
    <Section title="Cube settings">
      <form onSubmit={save} className="card">
        <Stack>
          <Field label="Name" htmlFor="name">
            <input id="name" value={name} onChange={(e) => setName(e.target.value)} required />
          </Field>

          <Field label="Moxfield URL (optional, for reference)" htmlFor="mox">
            <input
              id="mox"
              value={moxfieldUrl}
              onChange={(e) => setMoxfieldUrl(e.target.value)}
              placeholder="https://www.moxfield.com/decks/…"
            />
          </Field>

          <Field label="Description (optional)" htmlFor="desc">
            <textarea
              id="desc"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={3}
              className={styles.resizable}
            />
          </Field>

          <Field
            label="Card list"
            htmlFor="cards"
            hint="The pool is built from this list. Saving re-resolves cards against Scryfall and recomputes analytics."
          >
            <textarea
              id="cards"
              value={cardList}
              onChange={(e) => setCardList(e.target.value)}
              rows={12}
              placeholder={"One card per line:\n1 Sol Ring\n1 Lightning Bolt\nMana Crypt"}
              className={cx(styles.resizable, styles.mono)}
            />
          </Field>

          <Stack gap="xs">
            <FeatureCardPicker
              label="Feature cards (up to 3)"
              options={poolOptions}
              value={featured}
              onChange={(next) => {
                setFeatured(next);
                if (featuredErr) setErr(null);
              }}
            />
            {poolOptions.length === 0 && featured.length === 0 && (
              <p className={cx("muted", styles.note)}>Sync the card list to pick from its pool.</p>
            )}
            {featuredErr && (
              <p role="alert" className={cx(styles.note, styles.error)}>
                {featuredErr}
              </p>
            )}
          </Stack>

          {err !== null && !featuredErr && <p className={styles.error}>{errorText(err)}</p>}

          <Cluster>
            <button className="button" disabled={busy}>
              {busy ? "Saving…" : "Save changes"}
            </button>
            {cardList.trim() !== "" && (
              <button
                type="button"
                className={cx("button", styles.secondary)}
                onClick={sync}
                disabled={isActive(progress)}
              >
                {isActive(progress) ? "Syncing…" : "Re-sync from Scryfall"}
              </button>
            )}
          </Cluster>
          <SyncProgress status={progress} />
        </Stack>
      </form>
    </Section>
  );
}

function errorText(e: unknown): string {
  return String(e instanceof Error ? e.message : e);
}

// The server's featured-card rejections (httpapi/featured_cards.go) are plain 400s
// with no code; each message names featured cards, which is what sets them apart
// from the form's other 400s. Returns the message to show on the field, or null.
function featuredError(error: unknown): string | null {
  if (!isApiError(error) || error.status !== 400) return null;
  if (!/featured card/i.test(error.message)) return null;
  const m = error.message;
  return m.charAt(0).toUpperCase() + m.slice(1) + ".";
}
