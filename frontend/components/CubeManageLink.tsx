"use client";

import Link from "next/link";
import type { CubeRole } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { cubePath } from "@/lib/cube";
import { canManageCube } from "@/lib/cubeRole";

// The cube header's "Manage cube" button, for whoever can manage the cube: its owner, a
// cube admin, or a site admin. It reads the client session rather than the layout
// fetching /auth/me, because a server-side 401 there redirects to the landing — which
// would lock signed-out visitors out of public cubes.
export function CubeManageLink({
  cubeId,
  ownerId,
  viewerRole,
}: {
  cubeId: string;
  ownerId?: string;
  viewerRole?: CubeRole;
}) {
  const { me } = useSession();
  if (!canManageCube(me, ownerId, viewerRole)) return null;
  return (
    <Link href={cubePath(cubeId, "/manage")} className="button">
      Manage cube
    </Link>
  );
}
