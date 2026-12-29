"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { apiGetOptional, type CubeView } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { cx } from "@/lib/cx";
import { useSession } from "@/components/SessionProvider";
import { CubeVisibilityPanel } from "@/components/CubeVisibilityPanel";
import { Stack } from "@/components/layout";
import { SettingsSection } from "./SettingsSection";
import { MembersSection } from "./MembersSection";
import { CombosSection } from "./CombosSection";
import { DangerZoneSection } from "./DangerZoneSection";
import styles from "./manage.module.css";

// The owner's control panel for one cube: its settings + pool sync, its visibility,
// its members and invites, and its combos. Owner-or-admin only — the backend gates
// every action, and this page hides them from anyone else.
export default function ManageCubePage({ params }: { params: { id: string } }) {
  const cubeId = params.id;
  const { me, refresh: refreshSession } = useSession();
  const [view, setView] = useState<CubeView | null | undefined>(undefined);

  useEffect(() => {
    apiGetOptional<CubeView>(`/cubes/${cubeId}`).then((v) => setView(v));
  }, [cubeId]);

  if (me === undefined || view === undefined) return <p className={styles.root}>Loading…</p>;
  if (!view) {
    return (
      <p className={styles.root}>
        Cube not found. <Link href="/">Back to the dashboard</Link>.
      </p>
    );
  }
  const allowed = me && (me.role === "admin" || me.id === view.cube.owner_id);
  if (!allowed) {
    return (
      <p className={styles.root}>
        Only the cube owner can manage it. <Link href={cubePath(cubeId)}>Back to the cube</Link>.
      </p>
    );
  }

  return (
    <Stack gap="lg" className={cx(styles.root, styles.page)}>
      <SettingsSection cubeId={cubeId} onSaved={refreshSession} />
      <CubeVisibilityPanel cubeId={cubeId} initialPublic={view.cube.is_public} />
      <MembersSection cubeId={cubeId} />
      <CombosSection cubeId={cubeId} />
      <DangerZoneSection cubeId={cubeId} cubeName={view.cube.name} />
    </Stack>
  );
}
