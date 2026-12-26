import Link from "next/link";
import type { UserCube } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { relativeTime } from "@/lib/format";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";
import { DashboardSection } from "@/components/DashboardSection";

// The dashboard's "Latest cubes": cubes the caller owns or belongs to, most recently
// updated first. `cubes` is null while loading; the empty state links to
// /collections/new.
export function DashboardCubes({
  cubes,
  username,
}: {
  cubes: UserCube[] | null;
  username: string;
}) {
  return (
    <DashboardSection
      title="Latest cubes"
      seeAll={`/${username}/cubes`}
      loading={cubes === null}
      empty={
        cubes?.length === 0 ? (
          <>
            No cubes yet — <Link href="/collections/new">create one</Link>
          </>
        ) : null
      }
    >
      {cubes?.map((uc) => (
        <li key={uc.cube.id} className="row">
          <Link href={cubePath(uc.cube.id)} className="row-title" title={uc.cube.name}>
            {uc.cube.name}
          </Link>
          <span className="row-meta">
            <RoleBadge role={uc.role} />
            {!uc.cube.is_public && <PrivacyBadge isPublic={false} />}
          </span>
          <span className="row-aside hide-mobile">{relativeTime(uc.cube.updated_at)}</span>
        </li>
      ))}
    </DashboardSection>
  );
}
