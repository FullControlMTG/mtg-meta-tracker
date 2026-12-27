"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import {
  apiGetOptional,
  inferColors,
  inferCombos,
  isApiError,
  listUserCubes,
  type Collection,
  type Combo,
  type InferColorsResult,
  type NotMemberDetails,
  type PublicUser,
} from "@/lib/api";
import { ARCHETYPES, STATUSES } from "@/lib/decklist";
import { ColorPips } from "@/components/ColorPips";
import { CollectionPicker, type CollectionOption } from "@/components/CollectionPicker";
import { ConflictNotice } from "@/components/ConflictNotice";
import { PrivacyBadge } from "@/components/PrivacyBadge";

export interface DeckFormValues {
  name: string;
  archetype: string;
  status: string;
  playedAt: string;
  raw: string;
  userId: string;
  // In the order they were chosen; the first is the cube printings resolve against.
  collectionIds: string[];
  isPublic: boolean;
  wins: string;
  losses: string;
}

// What the page sends: the form's values, and whether the owner picker was offered.
// An owner the picker didn't offer must not be sent — the backend only lets an admin
// or the owner of one of the chosen cubes name someone else.
export interface DeckFormSubmit {
  values: DeckFormValues;
  canAssign: boolean;
}

type Props = {
  me: PublicUser;
  initial: DeckFormValues;
  // The deck's owner when editing, so the picker can show them even when they aren't
  // in its list.
  initialOwner?: PublicUser;
  // Cubes the deck is already filed under. Kept as options even when they aren't the
  // viewer's own (an admin editing someone's deck), so saving doesn't drop them.
  currentCollections?: Collection[];
  submitLabel: string;
  busyLabel: string;
  // Throws on failure; the form keeps every field as typed and renders the error.
  onSubmit: (s: DeckFormSubmit) => Promise<void>;
} & ({ mode: "create" } | { mode: "edit"; deckId: string });

// The deck fields shared by /decks/new and /decks/<id>/edit: the owner picker, the
// opt-in collection picker, privacy, the live color/combo preview, and (create only)
// an opt-in record for a deck filed under a collection.
export function DeckForm(props: Props) {
  const { me, initial, initialOwner, currentCollections, mode } = props;
  const isAdmin = me.role === "admin";

  const [v, setV] = useState<DeckFormValues>(initial);
  const set = <K extends keyof DeckFormValues>(k: K, val: DeckFormValues[K]) =>
    setV((prev) => ({ ...prev, [k]: val }));

  // Filing and a record are both opt-in. A preselected cube (?collection=<id>) or a
  // deck already filed starts with the box checked. A record only means something
  // inside a collection, so it is offered only once one is chosen.
  const [addToCollection, setAddToCollection] = useState(initial.collectionIds.length > 0);
  const [trackRecord, setTrackRecord] = useState(false);
  const showRecord = mode === "create" && v.collectionIds.length > 0;

  const [options, setOptions] = useState<CollectionOption[]>([]);
  const [users, setUsers] = useState<Record<string, PublicUser[]>>({});
  const [infer, setInfer] = useState<InferColorsResult | null>(null);
  const [combos, setCombos] = useState<Combo[]>([]);
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>();
  const requested = useRef(new Set<string>());

  // The viewer's cubes, plus any the deck is already in that aren't among them.
  // A failed read still lists those, so an edit can't silently drop the deck's cubes.
  useEffect(() => {
    listUserCubes(me.username)
      .catch(() => null)
      .then((ucs) => {
        const opts: CollectionOption[] = (ucs ?? []).map((uc) => ({
          cube: { id: uc.cube.id, name: uc.cube.name, is_public: uc.cube.is_public },
          role: uc.role,
        }));
        for (const c of currentCollections ?? []) {
          if (!opts.some((o) => o.cube.id === c.id)) opts.push({ cube: c });
        }
        setOptions(opts);
      });
  }, [me.username, currentCollections]);

  // The owner picker mirrors the backend's resolveOwner: an admin may pick anyone; the
  // owner of a chosen cube may pick that cube's members.
  const ownedSelected = useMemo(
    () =>
      v.collectionIds.filter((id) => options.some((o) => o.cube.id === id && o.role === "owner")),
    [v.collectionIds, options],
  );
  const canAssign = isAdmin || ownedSelected.length > 0;

  useEffect(() => {
    if (!canAssign) return;
    const keys = isAdmin ? ["*"] : ownedSelected;
    for (const key of keys) {
      if (requested.current.has(key)) continue;
      requested.current.add(key);
      const path = key === "*" ? "/users" : `/cubes/${encodeURIComponent(key)}/members`;
      apiGetOptional<PublicUser[]>(path, 0).then((us) =>
        setUsers((prev) => ({ ...prev, [key]: us ?? [] })),
      );
    }
  }, [canAssign, isAdmin, ownedSelected]);

  const ownerChoices = useMemo(() => {
    const keys = isAdmin ? ["*"] : ownedSelected;
    const byId = new Map<string, PublicUser>();
    for (const u of [me, initialOwner]) if (u) byId.set(u.id, u);
    for (const k of keys) for (const u of users[k] ?? []) byId.set(u.id, u);
    return [...byId.values()].sort((a, b) => a.username.localeCompare(b.username));
  }, [isAdmin, ownedSelected, users, me, initialOwner]);

  // Debounced live preview. Colors resolve against the first chosen cube's printings
  // (or Scryfall alone for a standalone deck); combos come from each chosen cube. Both
  // are best-effort: a failure shows nothing rather than blocking the form. A response
  // for a list or cube choice that has since changed is dropped, so a slow reply can't
  // overwrite a newer one.
  const collectionKey = v.collectionIds.join(",");
  useEffect(() => {
    const raw = v.raw;
    if (raw.trim() === "") {
      setInfer(null);
      setCombos([]);
      return;
    }
    const ids = collectionKey ? collectionKey.split(",") : [];
    let stale = false;
    clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      const colors = inferColors(
        ids.length > 0 ? { decklist_raw: raw, cube_id: ids[0] } : { decklist_raw: raw },
      );
      const comboLists = Promise.all(
        ids.map((id) =>
          inferCombos({ cube_id: id, decklist_raw: raw })
            .then((r) => r.combos ?? [])
            .catch(() => [] as Combo[]),
        ),
      );
      colors
        .catch(() => null)
        .then((r) => {
          if (!stale) setInfer(r);
        });
      comboLists.then((lists) => {
        if (!stale) setCombos(lists.flat());
      });
    }, 400);
    return () => {
      stale = true;
      clearTimeout(timer.current);
    };
  }, [v.raw, collectionKey]);

  function toggleCollections(on: boolean) {
    setAddToCollection(on);
    // Unchecking files the deck nowhere; re-checking starts from an empty picker.
    if (!on) set("collectionIds", []);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      // A record typed and then hidden (box unchecked, or every cube removed) must not
      // be sent.
      const values = showRecord && trackRecord ? v : { ...v, wins: "", losses: "" };
      await props.onSubmit({ values, canAssign });
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="card">
      {canAssign && (
        <>
          <label htmlFor="owner">Owner</label>
          <select id="owner" value={v.userId} onChange={(e) => set("userId", e.target.value)} required>
            {ownerChoices.map((u) => (
              <option key={u.id} value={u.id}>
                {u.display_name} (@{u.username})
              </option>
            ))}
          </select>
        </>
      )}

      <label htmlFor="name">Deck name</label>
      <input id="name" value={v.name} onChange={(e) => set("name", e.target.value)} required />

      <div className="form-row">
        <div>
          <label htmlFor="archetype">Archetype</label>
          <select
            id="archetype"
            value={v.archetype}
            onChange={(e) => set("archetype", e.target.value)}
          >
            <option value="">None</option>
            {ARCHETYPES.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
        </div>

        <div>
          <label htmlFor="played">Date played</label>
          <input
            id="played"
            type="date"
            value={v.playedAt}
            onChange={(e) => set("playedAt", e.target.value)}
            required
          />
        </div>

        {mode === "edit" && (
          <div>
            <label htmlFor="status">Status</label>
            <select
              id="status"
              value={v.status}
              onChange={(e) => set("status", e.target.value)}
            >
              {STATUSES.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>

      {mode === "create" ? (
        <label className="form-check">
          <input
            type="checkbox"
            checked={v.isPublic}
            onChange={(e) => set("isPublic", e.target.checked)}
          />
          Public
        </label>
      ) : (
        <div className="form-check">
          <span>Privacy</span>
          <PrivacyBadge isPublic={v.isPublic} />
          <Link href={`/decks/${props.deckId}`} className="tap-target">
            Change it on the deck page
          </Link>
        </div>
      )}

      <label className="form-check">
        <input
          type="checkbox"
          checked={addToCollection}
          onChange={(e) => toggleCollections(e.target.checked)}
        />
        Add to a collection
      </label>
      {addToCollection && (
        <CollectionPicker
          options={options}
          selected={v.collectionIds}
          onChange={(ids) => set("collectionIds", ids)}
        />
      )}

      <label htmlFor="list">Decklist</label>
      <textarea
        id="list"
        value={v.raw}
        onChange={(e) => set("raw", e.target.value)}
        rows={mode === "create" ? 8 : 12}
        placeholder={"1 Lightning Bolt\n1 Sol Ring\n…"}
        required
        style={{ fontFamily: "ui-monospace, monospace", resize: "vertical" }}
      />

      {infer && (
        <div className="card" style={{ marginTop: "0.5rem", padding: "0.6rem 0.9rem" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
            <ColorPips bits={infer.color_identity} splash={infer.splash_colors} showCode />
            <span className="muted">
              {infer.resolved?.length ?? 0} resolved
              {infer.unresolved && infer.unresolved.length > 0 && (
                <>
                  {" "}
                  · {infer.unresolved.length} unresolved: {infer.unresolved.slice(0, 5).join(", ")}
                  {infer.unresolved.length > 5 ? "…" : ""}
                </>
              )}
            </span>
          </div>
          {combos.length > 0 && (
            <p className="muted" style={{ margin: "0.5rem 0 0", fontSize: "0.85rem" }}>
              Combos: {combos.map((c) => c.name).join(", ")}
            </p>
          )}
        </div>
      )}

      {showRecord && (
        <label className="form-check">
          <input
            type="checkbox"
            checked={trackRecord}
            onChange={(e) => setTrackRecord(e.target.checked)}
          />
          Track record
        </label>
      )}
      {showRecord && trackRecord && (
        <>
          <label>Record</label>
          <div className="record-input" role="group" aria-label="Record">
            <input
              type="number"
              inputMode="numeric"
              min={0}
              placeholder="W"
              aria-label="Wins"
              value={v.wins}
              onChange={(e) => set("wins", e.target.value)}
            />
            <span aria-hidden="true">–</span>
            <input
              type="number"
              inputMode="numeric"
              min={0}
              placeholder="L"
              aria-label="Losses"
              value={v.losses}
              onChange={(e) => set("losses", e.target.value)}
            />
          </div>
        </>
      )}

      {err !== null && (
        <div style={{ marginTop: "0.75rem" }}>
          <ConflictNotice error={err} />
          <ErrorHint error={err} mode={mode} options={options} />
        </div>
      )}

      <button className="button" style={{ marginTop: "1rem" }} disabled={busy}>
        {busy ? props.busyLabel : props.submitLabel}
      </button>
    </form>
  );
}

// What the shared ConflictNotice can't know: which cube a not_member names, and that
// on create the Public checkbox is the other way out of a privacy conflict.
function ErrorHint({
  error,
  mode,
  options,
}: {
  error: unknown;
  mode: "create" | "edit";
  options: CollectionOption[];
}) {
  let text: string | null = null;
  if (isApiError(error, "not_member")) {
    const id = (error.details as NotMemberDetails | undefined)?.cube_id;
    const name = options.find((o) => o.cube.id === id)?.cube.name;
    text = `${name ? `"${name}"` : "That cube"}: pick an owner who is a member, or remove the cube from Collections.`;
  } else if (isApiError(error, "privacy_conflict") && mode === "create") {
    text = "Uncheck Public, or remove the private collection.";
  } else if (isApiError(error, "not_in_pool")) {
    text = "Nothing was saved. Fix the list, or remove that cube from Collections.";
  }
  if (!text) return null;
  return (
    <p className="muted" style={{ margin: "0.5rem 0 0", fontSize: "0.85rem" }}>
      {text}
    </p>
  );
}
