import Link from "next/link";
import type { ReactNode } from "react";

// The frame shared by the dashboard's "Latest …" lists, so both sections keep the same
// layout through loading and empty states: a header with a "See all" link, then a
// loading line, the `empty` prompt (when non-null), or the `children` rows.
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
        <Link href={seeAll} style={{ fontSize: "0.88rem" }}>
          See all
        </Link>
      </div>
      {loading ? (
        <p className="muted">Loading…</p>
      ) : empty ? (
        <p className="empty-prompt">{empty}</p>
      ) : (
        <ul style={{ listStyle: "none", margin: 0, padding: 0 }}>{children}</ul>
      )}
    </section>
  );
}

export const dashboardRowStyle: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  flexWrap: "wrap",
  gap: "0.5rem",
  padding: "0.45rem 0",
  borderBottom: "1px solid var(--border)",
};

export const dashboardTimeStyle: React.CSSProperties = {
  marginLeft: "auto",
  fontSize: "0.82rem",
  whiteSpace: "nowrap",
};
