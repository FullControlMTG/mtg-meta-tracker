import Link from "next/link";
import type { UserCube } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { relativeTime } from "@/lib/format";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";
import {
  DashboardSection,
  dashboardRowStyle,
  dashboardTimeStyle,
} from "@/components/DashboardSection";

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
    <DashboardSection
      title="Latest cubes"
      seeAll={`/${username}/cubes`}
      loading={cubes === null}
      empty={
        cubes?.length === 0 ? (
          <>
            No cubes yet — <a href={createHref}>create one</a>
          </>
        ) : null
      }
    >
      {cubes?.map((uc) => (
        <li key={uc.cube.id} style={dashboardRowStyle}>
          <Link href={cubePath(uc.cube.id)} style={{ fontWeight: 550 }}>
            {uc.cube.name}
          </Link>
          <RoleBadge role={uc.role} />
          {!uc.cube.is_public && <PrivacyBadge isPublic={false} />}
          <span className="muted" style={dashboardTimeStyle}>
            {relativeTime(uc.cube.updated_at)}
          </span>
        </li>
      ))}
    </DashboardSection>
  );
}
