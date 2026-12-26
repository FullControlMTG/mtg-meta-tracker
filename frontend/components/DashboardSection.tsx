import Link from "next/link";
import type { ReactNode } from "react";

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
    <section style={{ marginTop: "1.5rem" }}>
      <div style={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", gap: "1rem" }}>
        <h2 style={{ margin: "0 0 0.5rem" }}>{title}</h2>
        <Link href={seeAll} className="tap-target" style={{ fontSize: "0.88rem" }}>
          See all
        </Link>
      </div>
      {loading ? (
        <p className="muted">Loading…</p>
      ) : empty ? (
        <p className="empty-prompt">{empty}</p>
      ) : (
        <ul className="row-list">{children}</ul>
      )}
    </section>
  );
}
