"use client";

import Link from "next/link";
import { useSession } from "@/components/SessionProvider";
import { cubePath } from "@/lib/cube";

// The cube header's "Manage cube" button, for the owner or an admin only. It reads the
// client session rather than the layout fetching /auth/me, because a server-side 401
// there redirects to the landing — which would lock signed-out visitors out of public
// cubes.
export function CubeManageLink({ cubeId, ownerId }: { cubeId: string; ownerId?: string }) {
  const { me } = useSession();
  if (!me || (me.role !== "admin" && me.id !== ownerId)) return null;
  return (
    <Link href={cubePath(cubeId, "/manage")} className="button">
      Manage cube
    </Link>
  );
}
