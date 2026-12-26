"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import {
  listDecklists,
  listUserCubes,
  updatePins,
  type Profile,
} from "@/lib/api";
import { ConflictNotice } from "@/components/ConflictNotice";
import { Modal } from "@/components/Modal";
import { RoleBadge } from "@/components/RoleBadge";

// The D7 limits, mirrored so the picker stops where the server would reject.
const MAX_DECKS = 15;
const MAX_CUBES = 3;

// One pinnable thing, whichever kind: what the row shows and whether it can be pinned.
interface Option {
  id: string;
  name: string;
  isPublic: boolean;
  role?: "owner" | "member";
}

// The owner's "Edit pins" button and its modal. The candidates — their own decks and
// every cube they belong to — load when it opens, not with the page, since visitors
// never need them.
export function PinPicker({ profile }: { profile: Profile }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [decks, setDecks] = useState<Option[] | null>(null);
  const [cubes, setCubes] = useState<Option[] | null>(null);
  const [deckIds, setDeckIds] = useState<string[]>([]);
  const [cubeIds, setCubeIds] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function openPicker() {
    setDeckIds(profile.pinned_decks.map((d) => d.decklist.id));
    setCubeIds(profile.pinned_cubes.map((c) => c.cube.id));
    setError(null);
    setOpen(true);
    setLoading(true);
    const [deckList, cubeList] = await Promise.all([
      listDecklists({ user: profile.user.id, sort: "updated", limit: 200 }),
      listUserCubes(profile.user.username, 200),
    ]);
    // A null is an unavailable endpoint; the section says so instead of listing nothing.
    setDecks(
      deckList?.map((i) => ({
        id: i.decklist.id,
        name: i.decklist.name,
        isPublic: i.decklist.is_public,
      })) ?? null,
    );
    setCubes(
      cubeList?.map((c) => ({
        id: c.cube.id,
        name: c.cube.name,
        isPublic: c.cube.is_public,
        role: c.role,
      })) ?? null,
    );
    setLoading(false);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      await updatePins({ deck_ids: deckIds, cube_ids: cubeIds });
      setOpen(false);
      router.refresh();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <button type="button" className="ghost-button" onClick={openPicker}>
        Edit pins
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Edit pins"
        footer={
          <>
            <button type="button" className="ghost-button" onClick={() => setOpen(false)}>
              Cancel
            </button>
            <button
              type="button"
              className="button"
              onClick={save}
              disabled={busy || loading}
            >
              {busy ? "Saving…" : "Save"}
            </button>
          </>
        }
      >
        <ConflictNotice error={error} />
        {loading ? (
          <p className="muted">Loading…</p>
        ) : (
          <>
            <PinSection
              title="Decks"
              max={MAX_DECKS}
              options={decks}
              selected={deckIds}
              onChange={setDeckIds}
            />
            <PinSection
              title="Cubes"
              max={MAX_CUBES}
              options={cubes}
              selected={cubeIds}
              onChange={setCubeIds}
            />
          </>
        )}
      </Modal>
    </>
  );
}

// One kind's list: the pinned items first, in pin order with up/down controls, then
// everything else. Private items are listed but can't be checked — the server would
// refuse them (I2), and saying why beats hiding them.
function PinSection({
  title,
  max,
  options,
  selected,
  onChange,
}: {
  title: string;
  max: number;
  options: Option[] | null;
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  if (options === null) {
    return (
      <section style={{ marginBottom: "1rem" }}>
        <h3 style={{ margin: "0 0 0.4rem" }}>{title}</h3>
        <p className="muted">Couldn&apos;t load your {title.toLowerCase()}.</p>
      </section>
    );
  }
  const byId = new Map(options.map((o) => [o.id, o]));
  // A pin the candidate list doesn't carry still shows, so the owner can unpin it.
  const pinned = selected.map(
    (id) => byId.get(id) ?? { id, name: "(unavailable)", isPublic: true },
  );
  const rest = options.filter((o) => !selected.includes(o.id));
  const full = selected.length >= max;

  const move = (i: number, by: number) => {
    const next = [...selected];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    onChange(next);
  };

  return (
    <section style={{ marginBottom: "1rem" }}>
      <h3 style={{ margin: "0 0 0.4rem" }}>
        {title}{" "}
        <span className="muted" style={{ fontSize: "0.85rem", fontWeight: 400 }}>
          {selected.length}/{max}
        </span>
      </h3>
      {options.length === 0 && pinned.length === 0 && (
        <p className="empty-prompt">Nothing to pin yet.</p>
      )}
      <ul className="row-list">
        {pinned.map((o, i) => (
          <Row
            key={o.id}
            option={o}
            checked
            onToggle={() => onChange(selected.filter((x) => x !== o.id))}
          >
            <button
              type="button"
              className="ghost-button"
              aria-label={`Move ${o.name} up`}
              disabled={i === 0}
              onClick={() => move(i, -1)}
            >
              ↑
            </button>
            <button
              type="button"
              className="ghost-button"
              aria-label={`Move ${o.name} down`}
              disabled={i === pinned.length - 1}
              onClick={() => move(i, 1)}
            >
              ↓
            </button>
          </Row>
        ))}
        {rest.map((o) => (
          <Row
            key={o.id}
            option={o}
            checked={false}
            disabled={!o.isPublic || full}
            onToggle={() => onChange([...selected, o.id])}
          />
        ))}
      </ul>
    </section>
  );
}

function Row({
  option,
  checked,
  disabled = false,
  onToggle,
  children,
}: {
  option: Option;
  checked: boolean;
  disabled?: boolean;
  onToggle: () => void;
  children?: React.ReactNode;
}) {
  return (
    <li className="row">
      {/* The badge and the private note stay inside the label so they toggle too; the
          up/down buttons stay outside it so pressing one never flips the checkbox. */}
      <label
        style={{
          display: "flex",
          alignItems: "center",
          gap: "0.5rem",
          flex: 1,
          minWidth: 0,
          margin: 0,
          fontSize: "0.9rem",
          color: disabled ? "var(--muted)" : "var(--text)",
          cursor: disabled ? "default" : "pointer",
        }}
      >
        <input
          type="checkbox"
          checked={checked}
          disabled={disabled}
          onChange={onToggle}
          style={{ width: "auto" }}
        />
        <span className="row-title" title={option.name}>
          {option.name}
        </span>
        {(option.role || !option.isPublic) && (
          <span className="row-meta">
            {option.role && <RoleBadge role={option.role} />}
            {!option.isPublic && (
              // A phone keeps just "Private": the full note would squeeze the name to
              // nothing, and the deck's own page is where it gets made public.
              <span
                className="muted"
                style={{ fontSize: "0.78rem" }}
                title="Private — make it public to pin"
              >
                Private<span className="hide-mobile"> — make it public to pin</span>
              </span>
            )}
          </span>
        )}
      </label>
      {children && <span className="row-meta">{children}</span>}
    </li>
  );
}
