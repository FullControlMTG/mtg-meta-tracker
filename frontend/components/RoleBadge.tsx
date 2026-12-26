import type { CubeRole } from "@/lib/api";

// The viewer's — or a profile owner's — role in a cube: "Owner" or "Member".
export function RoleBadge({ role }: { role: CubeRole }) {
  return (
    <span className={`badge ${role === "owner" ? "badge-owner" : "badge-member"}`}>
      {role === "owner" ? "Owner" : "Member"}
    </span>
  );
}
