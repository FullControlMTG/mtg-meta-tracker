"use client";

import { useEffect, useState } from "react";
import { apiGetOptional, apiPost, type CubeInvite } from "@/lib/api";

// The caller's pending cube invites, with accept/decline. Shared by the dashboard and
// the /inbox page. onChange fires after a response so a host can refresh a
// count or a cube list.
export function InviteList({ onChange }: { onChange?: () => void }) {
  const [invites, setInvites] = useState<CubeInvite[] | null>(null);
  const [err, setErr] = useState<string | null>(null);

  function refresh() {
    apiGetOptional<CubeInvite[]>("/me/invites", 0).then((i) => setInvites(i ?? []));
  }
  useEffect(refresh, []);

  async function respond(invite: CubeInvite, accept: boolean) {
    setErr(null);
    try {
      await apiPost(`/invites/${invite.id}/${accept ? "accept" : "decline"}`);
      refresh();
      onChange?.();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  if (invites === null) return <p className="muted">Loading…</p>;
  if (invites.length === 0) return <p className="empty-prompt">No pending invites.</p>;

  return (
    <div>
      {err && <p style={{ color: "var(--bad)" }}>{err}</p>}
      <ul className="row-list">
        {invites.map((i) => {
          const label = i.invited_by
            ? `${i.cube_name} · invited by ${i.invited_by}`
            : i.cube_name;
          return (
            <li key={i.id} className="row">
              {/* The inviter rides in the title so it gives way with the name: the
                  buttons are what a phone has to keep on the line. */}
              <span className="row-title" title={label}>
                {i.cube_name}
                {i.invited_by && (
                  <span className="muted" style={{ fontWeight: 400 }}>
                    {" "}
                    · invited by {i.invited_by}
                  </span>
                )}
              </span>
              <span className="row-meta" style={{ marginLeft: "auto" }}>
                {/* .button's padding sized to the ghost button beside it, to keep the row
                    from being all button on a phone. */}
                <button
                  type="button"
                  className="button"
                  style={{ padding: "0.35rem 0.75rem" }}
                  onClick={() => respond(i, true)}
                >
                  Accept
                </button>
                <button
                  type="button"
                  className="ghost-button"
                  onClick={() => respond(i, false)}
                >
                  Decline
                </button>
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
