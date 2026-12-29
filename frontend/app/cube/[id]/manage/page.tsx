"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { apiGetOptional, type CubeView } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { cx } from "@/lib/cx";
import { canManageCube, isCubeOwnerLevel, viewerCubeRole } from "@/lib/cubeRole";
import { useSession } from "@/components/SessionProvider";
import { CubeVisibilityPanel } from "@/components/CubeVisibilityPanel";
import { Stack } from "@/components/layout";
import { SettingsSection } from "./SettingsSection";
import { MembersSection } from "./MembersSection";
import { CombosSection } from "./CombosSection";
import { DangerZoneSection } from "./DangerZoneSection";
import styles from "./manage.module.css";

// The control panel for one cube: its settings + pool sync, its visibility, its members
// and invites, and its combos — for the owner, a cube admin, or a site admin. The
// owner-level controls (admin promote/demote, transfer, delete) are the owner's or a
// site admin's only. The backend gates every action; this page hides what would 403.
export default function ManageCubePage({ params }: { params: { id: string } }) {
  const cubeId = params.id;
  const { me, refresh: refreshSession } = useSession();
  const router = useRouter();
  const [view, setView] = useState<CubeView | null | undefined>(undefined);

  const loadView = useCallback(() => {
    apiGetOptional<CubeView>(`/cubes/${cubeId}`, 0).then((v) => setView(v));
  }, [cubeId]);
  useEffect(loadView, [loadView]);

  // A caller who stepped down from admin loses manage access: reload this page's view
  // so its gate closes, and the server-rendered layout so its Manage button goes too.
  function onSteppedDown() {
    loadView();
    router.refresh();
  }

  if (me === undefined || view === undefined) return <p className={styles.root}>Loading…</p>;
  if (!view) {
    return (
      <p className={styles.root}>
        Cube not found. <Link href="/">Back to the dashboard</Link>.
      </p>
    );
  }
  const ownerId = view.cube.owner_id;
  if (!canManageCube(me, ownerId, view.viewer_role)) {
    return (
      <p className={styles.root}>
        Only the cube owner or an admin can manage it.{" "}
        <Link href={cubePath(cubeId)}>Back to the cube</Link>.
      </p>
    );
  }
  const ownerLevel = isCubeOwnerLevel(me, ownerId);

  return (
    <Stack gap="lg" className={cx(styles.root, styles.page)}>
      <SettingsSection cubeId={cubeId} onSaved={refreshSession} />
      <CubeVisibilityPanel cubeId={cubeId} initialPublic={view.cube.is_public} />
      <MembersSection
        cubeId={cubeId}
        ownerId={ownerId}
        meId={me?.id}
        viewerRole={viewerCubeRole(me, ownerId, view.viewer_role)}
        ownerLevel={ownerLevel}
        onSteppedDown={onSteppedDown}
      />
      <CombosSection cubeId={cubeId} />
      {/* TRANSFER OWNERSHIP SLOT: the transfer section (Cube admins 5/5) renders here,
          owner-level only, just above the Danger zone. */}
      {ownerLevel && <DangerZoneSection cubeId={cubeId} cubeName={view.cube.name} />}
    </Stack>
  );
}
