"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  apiGetOptional,
  apiPost,
  apiDelete,
  setCubeMemberRole,
  type CubeInvite,
  type CubeMember,
  type CubeRole,
  type PublicUser,
} from "@/lib/api";
import { cx } from "@/lib/cx";
import { memberActions, memberCubeRole, type MemberAction } from "@/lib/cubeRole";
import { RoleBadge } from "@/components/RoleBadge";
import { UserSearch } from "@/components/UserSearch";
import { Cluster, Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import styles from "./manage.module.css";

const ACTION_LABELS: Record<MemberAction, string> = {
  promote: "Make admin",
  demote: "Remove admin",
  "step-down": "Step down",
  remove: "Remove",
};

const STEP_DOWN_CONFIRM = "Step down to member? You'll lose manage access to this cube.";

// The cube's members with their roles, an invite search, and the invites still
// awaiting an answer. Which role controls a row shows is lib/cubeRole's memberActions.
export function MembersSection({
  cubeId,
  ownerId,
  meId,
  viewerRole,
  ownerLevel,
  onSteppedDown,
  onChanged,
}: {
  cubeId: string;
  ownerId?: string;
  meId?: string;
  viewerRole?: CubeRole;
  ownerLevel: boolean;
  onSteppedDown: () => void;
  // After any successful member change, for sections that read the same list.
  onChanged?: () => void;
}) {
  const [members, setMembers] = useState<CubeMember[]>([]);
  const [invites, setInvites] = useState<CubeInvite[]>([]);
  const [allUsers, setAllUsers] = useState<PublicUser[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [rowErr, setRowErr] = useState<string | null>(null);

  function refresh() {
    apiGetOptional<CubeMember[]>(`/cubes/${cubeId}/members`, 0).then((m) =>
      setMembers(m ?? []),
    );
    apiGetOptional<CubeInvite[]>(`/cubes/${cubeId}/invites`, 0).then((i) =>
      setInvites(i ?? []),
    );
  }
  useEffect(() => {
    refresh();
    apiGetOptional<PublicUser[]>("/users").then((us) => setAllUsers(us ?? []));
  }, [cubeId]);

  // The search offers everyone who isn't already a member or already invited.
  const memberIds = new Set(members.map((m) => m.id));
  const pendingIds = new Set(invites.map((i) => i.invitee_id));
  const candidates = allUsers.filter((u) => !memberIds.has(u.id) && !pendingIds.has(u.id));
  const canManage = ownerLevel || viewerRole === "owner" || viewerRole === "admin";

  async function invite(u: PublicUser) {
    setErr(null);
    try {
      await apiPost(`/cubes/${cubeId}/invites`, { username: u.username });
      refresh();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  // One row action. A failure shows inline under the list and leaves it as it was; only
  // a success refetches it.
  async function act(u: CubeMember, action: MemberAction) {
    setRowErr(null);
    const name = u.display_name;
    try {
      switch (action) {
        case "promote":
          await setCubeMemberRole(cubeId, u.id, "admin");
          break;
        case "demote":
          if (!window.confirm(`Remove ${name} as an admin? They stay a member.`)) return;
          await setCubeMemberRole(cubeId, u.id, "member");
          break;
        case "step-down":
          if (!window.confirm(STEP_DOWN_CONFIRM)) return;
          await setCubeMemberRole(cubeId, u.id, "member");
          onSteppedDown();
          return;
        case "remove":
          if (!window.confirm(`Remove ${name} from this cube?`)) return;
          await apiDelete(`/cubes/${cubeId}/members/${u.id}`);
          break;
      }
      refresh();
      onChanged?.();
    } catch (e) {
      setRowErr(String(e instanceof Error ? e.message : e));
    }
  }

  return (
    <Section title="Members">
      <Stack className="card">
        <Field label="Invite a member" htmlFor="invite-member" error={err}>
          <UserSearch
            id="invite-member"
            users={candidates}
            onSelect={invite}
            placeholder="Search users to invite…"
          />
        </Field>

        {members.length > 0 && (
          <Stack gap="xs">
            <ul className="row-list">
              {members.map((u) => {
                const role = memberCubeRole(u, ownerId);
                const actions = memberActions(role, u.id === meId, ownerLevel, canManage);
                return (
                  <li key={u.id} className="row">
                    <span className="row-title" title={`${u.display_name} @${u.username}`}>
                      <Link href={`/${u.username}`}>{u.display_name}</Link>{" "}
                      <span className={cx("muted", styles.sub)}>@{u.username}</span>
                      {/* Plain members carry no badge: on a list of members, "Member"
                          on every row is noise, and the two ranks above stand out. */}
                      {role !== "member" && (
                        <>
                          {" "}
                          <RoleBadge role={role} />
                        </>
                      )}
                    </span>
                    {actions.length > 0 && (
                      <Cluster as="span" gap="xs" className="row-aside">
                        {actions.map((a) => (
                          <button
                            key={a}
                            type="button"
                            className="ghost-button"
                            onClick={() => act(u, a)}
                            aria-label={`${ACTION_LABELS[a]}: ${u.display_name}`}
                          >
                            {ACTION_LABELS[a]}
                          </button>
                        ))}
                      </Cluster>
                    )}
                  </li>
                );
              })}
            </ul>
            {rowErr && (
              <p className={styles.error} role="alert">
                {rowErr}
              </p>
            )}
          </Stack>
        )}

        {invites.length > 0 && (
          <Stack gap="xs">
            <h3>Pending invites</h3>
            <ul className="row-list">
              {invites.map((i) => (
                <li key={i.id} className="row">
                  <span className="row-title" title={i.invitee_name}>
                    {i.invitee_name}
                  </span>
                  <span className="row-aside">invited, awaiting response</span>
                </li>
              ))}
            </ul>
          </Stack>
        )}
      </Stack>
    </Section>
  );
}
