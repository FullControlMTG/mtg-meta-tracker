"use client";

import { useEffect, useState } from "react";
import {
  apiGetOptional,
  apiPost,
  apiPatch,
  apiDelete,
  type Combo,
  type CubeCard,
} from "@/lib/api";
import { cx } from "@/lib/cx";
import { Cluster, Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import styles from "./manage.module.css";

const MIN_PIECES = 2;
const MAX_PIECES = 10;

function frontFace(name: string): string {
  const i = name.indexOf("/");
  return i >= 0 ? name.slice(0, i).trim() : name;
}

function poolIndex(cards: CubeCard[]): Map<string, CubeCard> {
  const idx = new Map<string, CubeCard>();
  for (const c of cards) {
    idx.set(c.card_name.toLowerCase(), c);
    idx.set(frontFace(c.card_name).toLowerCase(), c);
  }
  return idx;
}

// The cube's combos: a create/edit form over the pool, then the list.
export function CombosSection({ cubeId }: { cubeId: string }) {
  const [pool, setPool] = useState<CubeCard[]>([]);
  const [combos, setCombos] = useState<Combo[]>([]);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [pieces, setPieces] = useState<string[]>(["", ""]);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function refreshCombos() {
    apiGetOptional<Combo[]>(`/cubes/${cubeId}/combos`).then((cs) => setCombos(cs ?? []));
  }
  useEffect(() => {
    apiGetOptional<CubeCard[]>(`/cubes/${cubeId}/cards`).then((cs) => setPool(cs ?? []));
    refreshCombos();
  }, [cubeId]);

  function resetForm() {
    setEditingId(null);
    setName("");
    setDescription("");
    setPieces(["", ""]);
    setErr(null);
  }
  function startEdit(combo: Combo) {
    setEditingId(combo.id);
    setName(combo.name);
    setDescription(combo.description ?? "");
    setPieces(combo.cards.map((c) => c.card_name));
    setErr(null);
  }
  function setPiece(i: number, value: string) {
    setPieces((p) => p.map((v, j) => (j === i ? value : v)));
  }
  function removePiece(i: number) {
    setPieces((p) => (p.length <= MIN_PIECES ? p.map((v, j) => (j === i ? "" : v)) : p.filter((_, j) => j !== i)));
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    const idx = poolIndex(pool);
    const typed = pieces.map((p) => p.trim()).filter((p) => p !== "");
    const missing = typed.filter((p) => !idx.has(p.toLowerCase()));
    if (missing.length > 0) {
      setErr(`Not in this cube's pool: ${missing.join(", ")}`);
      return;
    }
    const cardIds = Array.from(new Set(typed.map((p) => idx.get(p.toLowerCase())!.card_id)));
    if (cardIds.length < MIN_PIECES) {
      setErr("A combo needs at least two different cards.");
      return;
    }
    setBusy(true);
    try {
      const body = { name, description, card_ids: cardIds };
      if (editingId) await apiPatch<Combo>(`/combos/${editingId}`, body);
      else await apiPost<Combo>(`/cubes/${cubeId}/combos`, body);
      resetForm();
      refreshCombos();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  async function remove(combo: Combo) {
    if (!window.confirm(`Delete combo "${combo.name}"? Decks will stop reporting it.`)) return;
    try {
      await apiDelete(`/combos/${combo.id}`);
      if (editingId === combo.id) resetForm();
      refreshCombos();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  return (
    <Section title="Combos">
      <Stack className="card">
        <p className={cx("muted", styles.note)}>
          Name a set of cards that play together; any deck whose mainboard holds all of them lists
          the combo on its page.
        </p>

        <datalist id="pool-cards">
          {pool.map((c) => (
            <option key={c.card_id} value={c.card_name} />
          ))}
        </datalist>

        <form onSubmit={submit}>
          <Stack>
            <Field label={editingId ? "Edit combo" : "New combo"} htmlFor="cname">
              <input
                id="cname"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Thoracle"
                required
              />
            </Field>

            <Field label="Description (optional)" htmlFor="cdesc">
              <input
                id="cdesc"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Empty your library, then win on the Oracle trigger"
              />
            </Field>

            {/* A group rather than a Field: the label names every piece input, and each
                carries its own aria-label. */}
            <Stack gap="xs">
              <label>Cards</label>
              <Stack gap="sm">
                {pieces.map((p, i) => (
                  <div key={i} className={styles.piece}>
                    <input
                      list="pool-cards"
                      value={p}
                      onChange={(e) => setPiece(i, e.target.value)}
                      placeholder={`Card ${i + 1}`}
                      aria-label={`Card ${i + 1}`}
                    />
                    <button
                      type="button"
                      className={cx("button", styles.secondary)}
                      onClick={() => removePiece(i)}
                      aria-label={`Remove card ${i + 1}`}
                    >
                      ✕
                    </button>
                  </div>
                ))}
                <Cluster>
                  <button
                    type="button"
                    className={cx("button", styles.secondary)}
                    onClick={() => setPieces((ps) => [...ps, ""])}
                    disabled={pieces.length >= MAX_PIECES}
                  >
                    + Add card
                  </button>
                </Cluster>
              </Stack>
            </Stack>

            {err && <p className={styles.error}>{err}</p>}

            <Cluster>
              <button className="button" disabled={busy}>
                {busy ? "Saving…" : editingId ? "Save changes" : "Create combo"}
              </button>
              {editingId && (
                <button
                  type="button"
                  className={cx("button", styles.secondary)}
                  onClick={resetForm}
                >
                  Cancel
                </button>
              )}
            </Cluster>
          </Stack>
        </form>

        {combos.length > 0 && (
          <ul className="row-list">
            {combos.map((combo) => {
              const pieces = combo.cards.map((c) => c.card_name).join(" + ");
              return (
                <li key={combo.id} className="row">
                  <span className="row-title" title={`${combo.name} — ${pieces}`}>
                    {combo.name}
                    <span className={cx("muted", styles.sub)}> — {pieces}</span>
                  </span>
                  <Cluster as="span" gap="xs" className="row-aside">
                    <button
                      type="button"
                      className="ghost-button"
                      onClick={() => startEdit(combo)}
                      aria-label={`Edit combo ${combo.name}`}
                    >
                      Edit
                    </button>
                    <button
                      type="button"
                      className="ghost-button"
                      onClick={() => remove(combo)}
                      aria-label={`Delete combo ${combo.name}`}
                    >
                      Delete
                    </button>
                  </Cluster>
                </li>
              );
            })}
          </ul>
        )}
      </Stack>
    </Section>
  );
}
