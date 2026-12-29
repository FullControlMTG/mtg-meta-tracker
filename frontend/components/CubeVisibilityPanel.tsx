"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { isApiError, setCubeVisibility, type ConfirmRequiredDetails, type VisibilityImpact } from "@/lib/api";
import { Modal } from "@/components/Modal";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { ConflictNotice } from "@/components/ConflictNotice";
import { plural } from "@/lib/format";
import { cx } from "@/lib/cx";
import { Cluster, Stack } from "@/components/layout";
import styles from "./CubeVisibilityPanel.module.css";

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

  // A section of the manage page: its .section-head, then its card. The modal renders
  // nothing until it opens, and then it's fixed over the page, so it takes no space here.
  return (
    <Stack as="section" gap="sm">
      <div className="section-head">
        <h2 className="section-title">
          Visibility <PrivacyBadge isPublic={isPublic} />
        </h2>
      </div>
      <Stack gap="sm" className="card">
        <p className={cx("muted", styles.note)}>
          {isPublic
            ? "Anyone can browse this cube, signed out included."
            : "Only members and admins can see this cube."}
        </p>
        <ConflictNotice error={err} />
        <Cluster>
          <button
            type="button"
            className="button"
            onClick={() => apply(!isPublic, false)}
            disabled={busy}
          >
            {busy ? "Saving…" : isPublic ? "Make private" : "Make public"}
          </button>
        </Cluster>
      </Stack>

      <Modal
        open={impact !== null}
        onClose={() => setImpact(null)}
        title="Make this cube private?"
        footer={
          <>
            <button
              type="button"
              className={cx("button", styles.secondary)}
              onClick={() => setImpact(null)}
              disabled={busy}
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
    </Stack>
  );
}

function ImpactSummary({ impact }: { impact: VisibilityImpact }) {
  const { decks } = impact;
  const pins = impact.deck_pins_removed + impact.cube_pins_removed;
  return (
    <Stack gap="sm">
      {decks.length > 0 && (
        <Stack gap="sm">
          <p>{plural(decks.length, "deck")} filed under this cube will become private:</p>
          <ul className={cx("row-list", styles.impactList)}>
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
        </Stack>
      )}
      <p>
        {plural(pins, "pin")} will be removed and {plural(impact.users_notified, "user")} will be
        notified.
      </p>
    </Stack>
  );
}
