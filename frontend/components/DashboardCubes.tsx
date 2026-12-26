import Link from "next/link";
import type { UserCube } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { relativeTime } from "@/lib/format";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";
import { SectionHeader, rowStyle, timeStyle } from "@/components/DashboardDecks";

// The dashboard's "Latest cubes": cubes the caller owns or belongs to, most recently
// updated first. `cubes` is null while loading; `createHref` points at the page's
// create-cube form.
export function DashboardCubes({
  cubes,
  username,
  createHref,
}: {
  cubes: UserCube[] | null;
  username: string;
  createHref: string;
}) {
  return (
    <section style={{ marginTop: "1.5rem" }}>
      <SectionHeader title="Latest cubes" seeAll={`/${username}/cubes`} />
      {cubes === null ? (
        <p className="muted">Loading…</p>
      ) : cubes.length === 0 ? (
        <p className="empty-prompt">
          No cubes yet — <a href={createHref}>create one</a>
        </p>
      ) : (
        <ul style={{ listStyle: "none", margin: 0, padding: 0 }}>
          {cubes.map((uc) => (
            <li key={uc.cube.id} style={rowStyle}>
              <Link href={cubePath(uc.cube.id)} style={{ fontWeight: 550 }}>
                {uc.cube.name}
              </Link>
              <RoleBadge role={uc.role} />
              {!uc.cube.is_public && <PrivacyBadge isPublic={false} />}
              <span className="muted" style={timeStyle}>
                {relativeTime(uc.cube.updated_at)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
