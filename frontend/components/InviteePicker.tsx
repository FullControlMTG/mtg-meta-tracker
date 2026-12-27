"use client";

import type { PublicUser } from "@/lib/api";
import { UserSearch } from "@/components/UserSearch";

function addInvitee(selected: string[], id: string): string[] {
  return selected.includes(id) ? selected : [...selected, id];
}

function removeInvitee(selected: string[], id: string): string[] {
  return selected.filter((s) => s !== id);
}

// The Members field of the create-collection form: a user search over everyone not
// yet staged, and the staged invitees as removable chips in the order they were
// picked. It renders no label; `CollectionForm` owns that. With no one to invite it
// renders nothing, since the form hides the field then anyway.
export function InviteePicker({
  users,
  selected,
  onChange,
}: {
  users: PublicUser[];
  selected: string[];
  onChange: (ids: string[]) => void;
}) {
  if (users.length === 0) return null;

  const byId = new Map(users.map((u) => [u.id, u]));
  const chosen = selected.flatMap((id) => byId.get(id) ?? []);
  const available = users.filter((u) => !selected.includes(u.id));

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "0.5rem", marginTop: "0.25rem" }}>
      <UserSearch
        users={available}
        onSelect={(u) => onChange(addInvitee(selected, u.id))}
        placeholder="Search users to invite…"
      />

      {chosen.length > 0 && (
        <ul
          className="chips"
          aria-label="Invitees"
          style={{ listStyle: "none", margin: 0, padding: 0, maxWidth: "100%" }}
        >
          {chosen.map((u) => (
            <li
              key={u.id}
              className="chip"
              title={`${u.display_name} @${u.username}`}
              style={{ gap: "0.35rem", padding: "0 0 0 8px", maxWidth: "100%", minWidth: 0 }}
            >
              <span
                className="chip-name"
                style={{ minWidth: 0, overflow: "hidden", textOverflow: "ellipsis" }}
              >
                {u.display_name} <span className="muted">@{u.username}</span>
              </span>
              <button
                type="button"
                aria-label={`Remove ${u.display_name}`}
                onClick={() => onChange(removeInvitee(selected, u.id))}
                // A 32px touch target that doesn't grow the chip: the negative block
                // margin hands the extra height back to the line.
                style={{
                  flex: "none",
                  width: 32,
                  height: 32,
                  margin: "-7px 0",
                  padding: 0,
                  border: "none",
                  borderRadius: 999,
                  background: "transparent",
                  color: "inherit",
                  font: "inherit",
                  fontSize: "1rem",
                  lineHeight: 1,
                  cursor: "pointer",
                }}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
