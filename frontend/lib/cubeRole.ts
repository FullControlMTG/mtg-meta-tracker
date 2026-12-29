import type { CubeMember, CubeRole, PublicUser } from "@/lib/api";

// Who may do what in a cube, as the UI decides which controls to show. The backend
// enforces every one of these; this only keeps the page from offering a button that
// would 403. viewer_role and cube_role may be absent (signed out, a non-member, or a
// backend that predates cube admins), so each rule also derives from owner_id — that
// keeps owners and site admins working exactly as before cube admins shipped.

type Me = PublicUser | null | undefined;

// The viewer's effective role: the server's, else "owner" by owner_id, else none.
export function viewerCubeRole(
  me: Me,
  ownerId: string | undefined,
  viewerRole: CubeRole | undefined,
): CubeRole | undefined {
  if (viewerRole) return viewerRole;
  if (me && ownerId && me.id === ownerId) return "owner";
  return undefined;
}

// Settings, visibility, members, combos and invites: the owner, a cube admin, or a
// site admin.
export function canManageCube(
  me: Me,
  ownerId: string | undefined,
  viewerRole: CubeRole | undefined,
): boolean {
  if (!me) return false;
  if (me.role === "admin") return true;
  const role = viewerCubeRole(me, ownerId, viewerRole);
  return role === "owner" || role === "admin";
}

// Promote/demote admins, transfer ownership, delete: the owner or a site admin. Read
// from owner_id alone, not viewer_role, so a stale view can never grant it.
export function isCubeOwnerLevel(me: Me, ownerId: string | undefined): boolean {
  if (!me) return false;
  return me.role === "admin" || (ownerId !== undefined && me.id === ownerId);
}

// A member row's role: the server's cube_role, else "owner" by owner_id, else member.
export function memberCubeRole(m: CubeMember, ownerId: string | undefined): CubeRole {
  if (m.cube_role) return m.cube_role;
  return ownerId !== undefined && m.id === ownerId ? "owner" : "member";
}

export type MemberAction = "promote" | "demote" | "step-down" | "remove";

// The controls a manager — a caller canManageCube already admitted — sees on one member
// row, in display order. Mirrors the contract's table: only owner-level users touch
// admins, an admin may step themselves down, and nobody acts on the owner (transfer
// ownership instead).
export function memberActions(
  memberRole: CubeRole,
  isSelf: boolean,
  ownerLevel: boolean,
): MemberAction[] {
  if (memberRole === "owner") return [];
  if (memberRole === "admin") {
    if (ownerLevel) return ["demote", "remove"];
    return isSelf ? ["step-down"] : [];
  }
  return ownerLevel ? ["promote", "remove"] : ["remove"];
}
