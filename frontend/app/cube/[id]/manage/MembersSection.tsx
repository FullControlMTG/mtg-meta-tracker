"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  apiGetOptional,
  apiPost,
  apiDelete,
  type CubeInvite,
  type PublicUser,
} from "@/lib/api";
import { cx } from "@/lib/cx";
import { UserSearch } from "@/components/UserSearch";
import { Field, Stack } from "@/components/layout";
import { Section } from "./Section";
import styles from "./manage.module.css";

// The cube's members, an invite search, and the invites still awaiting an answer.
export function MembersSection({ cubeId }: { cubeId: string }) {
  const [members, setMembers] = useState<PublicUser[]>([]);
  const [invites, setInvites] = useState<CubeInvite[]>([]);
  const [allUsers, setAllUsers] = useState<PublicUser[]>([]);
  const [err, setErr] = useState<string | null>(null);

  function refresh() {
    apiGetOptional<PublicUser[]>(`/cubes/${cubeId}/members`).then((m) => setMembers(m ?? []));
    apiGetOptional<CubeInvite[]>(`/cubes/${cubeId}/invites`).then((i) => setInvites(i ?? []));
  }
  useEffect(() => {
    refresh();
    apiGetOptional<PublicUser[]>("/users").then((us) => setAllUsers(us ?? []));
  }, [cubeId]);

  // The search offers everyone who isn't already a member or already invited.
  const memberIds = new Set(members.map((m) => m.id));
  const pendingIds = new Set(invites.map((i) => i.invitee_id));
  const candidates = allUsers.filter((u) => !memberIds.has(u.id) && !pendingIds.has(u.id));

  async function invite(u: PublicUser) {
    setErr(null);
    try {
      await apiPost(`/cubes/${cubeId}/invites`, { username: u.username });
      refresh();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    }
  }

  async function removeMember(u: PublicUser) {
    if (!window.confirm(`Remove ${u.display_name} from this cube?`)) return;
    try {
      await apiDelete(`/cubes/${cubeId}/members/${u.id}`);
      refresh();
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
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
          <ul className="row-list">
            {members.map((u) => (
              <li key={u.id} className="row">
                <span className="row-title" title={`${u.display_name} @${u.username}`}>
                  <Link href={`/${u.username}`}>{u.display_name}</Link>{" "}
                  <span className={cx("muted", styles.sub)}>@{u.username}</span>
                </span>
                <span className="row-aside">
                  <button
                    type="button"
                    className="ghost-button"
                    onClick={() => removeMember(u)}
                    aria-label={`Remove ${u.display_name}`}
                  >
                    Remove
                  </button>
                </span>
              </li>
            ))}
          </ul>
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
