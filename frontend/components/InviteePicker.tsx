"use client";

import type { PublicUser } from "@/lib/api";
import { cx } from "@/lib/cx";
import { UserSearch } from "@/components/UserSearch";
import { Stack } from "@/components/layout";
import styles from "./InviteePicker.module.css";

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
    <Stack gap="sm">
      <UserSearch
        users={available}
        onSelect={(u) => onChange(addInvitee(selected, u.id))}
        placeholder="Search users to invite…"
      />

      {chosen.length > 0 && (
        <ul className={cx("chips", styles.chips)} aria-label="Invitees">
          {chosen.map((u) => (
            <li
              key={u.id}
              className={cx("chip", styles.chip)}
              title={`${u.display_name} @${u.username}`}
            >
              <span className={cx("chip-name", styles.name)}>
                {u.display_name} <span className="muted">@{u.username}</span>
              </span>
              <button
                type="button"
                className={styles.remove}
                aria-label={`Remove ${u.display_name}`}
                onClick={() => onChange(removeInvitee(selected, u.id))}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </Stack>
  );
}
