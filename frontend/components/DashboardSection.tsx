import Link from "next/link";
import type { ReactNode } from "react";
import { Cluster, Stack } from "@/components/layout";
import styles from "./DashboardSection.module.css";

// The frame shared by the dashboard's "Latest …" lists, so both sections keep the same
// layout through loading and empty states: a header with a "See all" link, then a
// loading line, the `empty` prompt (when non-null), or the `children` rows — `.row`
// items, one line each.
export function DashboardSection({
  title,
  seeAll,
  loading,
  empty,
  children,
}: {
  title: string;
  seeAll: string;
  loading: boolean;
  empty: ReactNode | null;
  children: ReactNode;
}) {
  return (
    <Stack as="section" gap="sm">
      <Cluster justify="between" align="baseline" gap="md">
        <h2 className={styles.title}>{title}</h2>
        <Link href={seeAll} className={`tap-target ${styles.seeAll}`}>
          See all
        </Link>
      </Cluster>
      {loading ? (
        <p className="muted">Loading…</p>
      ) : empty ? (
        <p className="empty-prompt">{empty}</p>
      ) : (
        <ul className="row-list">{children}</ul>
      )}
    </Stack>
  );
}
