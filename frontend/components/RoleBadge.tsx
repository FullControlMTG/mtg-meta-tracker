import type { CubeRole } from "@/lib/api";
import styles from "./RoleBadge.module.css";

const LABELS: Record<CubeRole, string> = { owner: "Owner", admin: "Admin", member: "Member" };

// The viewer's — or a profile owner's — role in a cube: "Owner", "Admin" or "Member".
export function RoleBadge({ role }: { role: CubeRole }) {
  const cls =
    role === "owner" ? "badge-owner" : role === "admin" ? styles.admin : "badge-member";
  return <span className={`badge ${cls}`}>{LABELS[role]}</span>;
}
