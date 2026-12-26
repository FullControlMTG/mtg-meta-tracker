"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { isApiError, setCubeVisibility, type ConfirmRequiredDetails, type VisibilityImpact } from "@/lib/api";
import { Modal } from "@/components/Modal";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { ConflictNotice } from "@/components/ConflictNotice";

// The manage page's public/private switch. Going private is asked first without
// `confirm`: a cube with nothing to undo switches at once, and one whose decks or pins
// would change answers 409 confirm_required with the impact, which this shows in a
// modal before resending with confirm. Going public only touches the cube, so it never
// asks.
export function CubeVisibilityPanel({ cubeId, initialPublic }: { cubeId: string; initialPublic: boolean }) {
  const router = useRouter();
  const [isPublic, setIsPublic] = useState(initialPublic);
  const [impact, setImpact] = useState<VisibilityImpact | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);

  async function apply(target: boolean, confirm: boolean) {
    setBusy(true);
    setErr(null);
    try {
      const res = await setCubeVisibility(cubeId, target, confirm);
      setIsPublic(res.cube.is_public);
      setImpact(null);
      // The cube header's badge is server-rendered; re-render it.
      router.refresh();
    } catch (e) {
      if (!confirm && isApiError(e, "confirm_required")) {
        setImpact((e.details as ConfirmRequiredDetails).impact);
      } else {
        setImpact(null);
        setErr(e);
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="card" style={{ marginTop: "1rem" }}>
      <h2 style={{ marginTop: 0 }}>
        Visibility <PrivacyBadge isPublic={isPublic} />
      </h2>
      <p className="muted" style={{ marginTop: "-0.25rem", fontSize: "0.85rem" }}>
        {isPublic
          ? "Anyone can browse this cube, signed out included."
          : "Only members and admins can see this cube."}
      </p>
      <ConflictNotice error={err} />
      <button
        type="button"
        className="button"
        onClick={() => apply(!isPublic, false)}
        disabled={busy}
        style={{ marginTop: "0.5rem" }}
      >
        {busy ? "Saving…" : isPublic ? "Make private" : "Make public"}
      </button>

      <Modal
        open={impact !== null}
        onClose={() => setImpact(null)}
        title="Make this cube private?"
        footer={
          <>
            <button
              type="button"
              className="button"
              onClick={() => setImpact(null)}
              disabled={busy}
              style={{ background: "var(--surface)", color: "var(--text)", border: "1px solid var(--border)" }}
            >
              Cancel
            </button>
            <button type="button" className="button" onClick={() => apply(false, true)} disabled={busy}>
              {busy ? "Saving…" : "Make private"}
            </button>
          </>
        }
      >
        {impact && <ImpactSummary impact={impact} />}
      </Modal>
    </div>
  );
}

function ImpactSummary({ impact }: { impact: VisibilityImpact }) {
  const { decks } = impact;
  const pins = impact.deck_pins_removed + impact.cube_pins_removed;
  return (
    <>
      {decks.length > 0 && (
        <>
          <p style={{ marginTop: 0 }}>
            {plural(decks.length, "deck")} filed under this cube will become private:
          </p>
          <ul
            className="row-list"
            style={{ margin: "0 0 0.75rem", maxHeight: "12rem", overflowY: "auto" }}
          >
            {decks.map((d) => (
              <li key={d.id} className="row">
                {/* A link so a name cut short on a phone is still a tap away in full. */}
                <Link href={`/decks/${d.id}`} className="row-title" title={d.name}>
                  {d.name}
                </Link>
                <span className="row-aside">{d.owner_username}</span>
              </li>
            ))}
          </ul>
        </>
      )}
      <p style={{ margin: 0 }}>
        {plural(pins, "pin")} will be removed and {plural(impact.users_notified, "user")} will be
        notified.
      </p>
    </>
  );
}

function plural(n: number, noun: string): string {
  return `${n} ${noun}${n === 1 ? "" : "s"}`;
}
