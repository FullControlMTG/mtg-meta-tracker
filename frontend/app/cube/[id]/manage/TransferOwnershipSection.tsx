"use client";

import { useCallback, useEffect, useState } from "react";
import { apiGetOptional, transferCube, type CubeMember } from "@/lib/api";
import { cx } from "@/lib/cx";
import { memberCubeRole } from "@/lib/cubeRole";
import { Modal } from "@/components/Modal";
import { Cluster, Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import styles from "./manage.module.css";

// Handing a cube to one of its admins. The transfer is immediate and only the new owner
// can undo it, so it takes two steps: pick the admin, then read what changes and type the
// cube's name (the backend checks that name too). Owner-level only; the page gates it.
export function TransferOwnershipSection({
  cubeId,
  cubeName,
  ownerId,
  isOwner,
  membersRev,
  onTransferred,
}: {
  cubeId: string;
  cubeName: string;
  ownerId?: string;
  // False for a site admin acting on someone else's cube: the warning then speaks
  // about the current owner rather than "you".
  isOwner: boolean;
  // Bumped by the page when the members list changes, so a member just promoted on
  // this page is offered without a reload.
  membersRev: number;
  onTransferred: () => void;
}) {
  const [admins, setAdmins] = useState<CubeMember[] | null>(null);
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState<1 | 2>(1);
  const [pickedId, setPickedId] = useState<string | null>(null);
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const loadAdmins = useCallback(() => {
    apiGetOptional<CubeMember[]>(`/cubes/${cubeId}/members`, 0).then((ms) =>
      setAdmins((ms ?? []).filter((m) => memberCubeRole(m, ownerId) === "admin")),
    );
  }, [cubeId, ownerId]);
  useEffect(loadAdmins, [loadAdmins, membersRev]);

  const picked = admins?.find((a) => a.id === pickedId) ?? null;
  const armed = picked !== null && confirm.trim() === cubeName;
  const noAdmins = admins !== null && admins.length === 0;

  function start() {
    setStep(1);
    setPickedId(null);
    setConfirm("");
    setErr(null);
    setOpen(true);
  }

  function close() {
    if (!busy) setOpen(false);
  }

  async function transfer() {
    if (!armed || !picked) return;
    setBusy(true);
    setErr(null);
    try {
      await transferCube(cubeId, { new_owner_id: picked.id, confirm_name: confirm });
      setBusy(false);
      setOpen(false);
      onTransferred();
    } catch (e) {
      // Stay on step 2 with the typed name, so a 409 (they were demoted meanwhile) or a
      // 400 reads in place.
      setErr(String(e instanceof Error ? e.message : e));
      setBusy(false);
    }
  }

  const footer =
    step === 1 ? (
      <>
        <button type="button" className={cx("button", styles.secondary)} onClick={close}>
          Cancel
        </button>
        <button
          type="button"
          className="button"
          onClick={() => setStep(2)}
          disabled={picked === null}
        >
          Continue
        </button>
      </>
    ) : (
      <>
        <button
          type="button"
          className={cx("button", styles.secondary)}
          onClick={() => {
            setErr(null);
            setStep(1);
          }}
          disabled={busy}
        >
          Back
        </button>
        <button
          type="button"
          className={cx("button", armed ? styles.deleteArmed : styles.deleteIdle)}
          onClick={transfer}
          disabled={!armed || busy}
        >
          {busy ? "Transferring…" : "Transfer"}
        </button>
      </>
    );

  return (
    <Section title="Transfer ownership">
      <Stack className="card">
        <p className={cx("muted", styles.note)}>Hand this cube to one of its admins.</p>
        <Stack gap="xs">
          <Cluster>
            <button
              type="button"
              className={cx("button", styles.secondary)}
              onClick={start}
              disabled={admins === null || noAdmins}
              aria-describedby={noAdmins ? "transfer-hint" : undefined}
            >
              Transfer ownership…
            </button>
          </Cluster>
          {noAdmins && (
            <p id="transfer-hint" className={cx("muted", styles.note)}>
              Promote a member to admin first.
            </p>
          )}
        </Stack>
      </Stack>

      <Modal open={open} onClose={close} title="Transfer ownership" footer={footer}>
        {step === 1 ? (
          <fieldset className={styles.choices}>
            <legend>New owner</legend>
            {(admins ?? []).map((a) => (
              <label key={a.id} className={styles.choice}>
                <input
                  type="radio"
                  name="new-owner"
                  value={a.id}
                  checked={pickedId === a.id}
                  onChange={() => setPickedId(a.id)}
                />
                <span className={styles.wrap}>
                  {a.display_name} <span className="muted">@{a.username}</span>
                </span>
              </label>
            ))}
          </fieldset>
        ) : (
          picked && (
            <Stack>
              <p className={styles.wrap}>
                <strong>{picked.display_name}</strong> will become the owner.{" "}
                {warning(isOwner, ownerId !== undefined)}
              </p>
              <Field
                label={
                  <>
                    Type <strong className={styles.wrap}>{cubeName}</strong> to confirm
                  </>
                }
                htmlFor="transfer-confirm-name"
                error={err}
              >
                <input
                  id="transfer-confirm-name"
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  autoComplete="off"
                  autoFocus
                />
              </Field>
            </Stack>
          )
        )}
      </Modal>
    </Section>
  );
}

// What the transfer costs the person giving the cube up. A site admin transferring
// someone else's cube keeps their site-wide access, so the copy is about the owner; an
// orphaned cube has no owner to demote.
function warning(isOwner: boolean, hasOwner: boolean): string {
  const loses =
    "no longer be able to delete this cube, manage admins, or transfer it, and only " +
    "the new owner can give it back.";
  if (isOwner) return `You'll become an admin. You will ${loses}`;
  if (hasOwner) return `The current owner will become an admin. They will ${loses}`;
  return "Only the new owner will be able to give it back.";
}
