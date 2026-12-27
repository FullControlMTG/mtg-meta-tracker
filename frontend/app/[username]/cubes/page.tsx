import Link from "next/link";
import { notFound } from "next/navigation";
import { getProfile, listUserCubes } from "@/lib/api";
import { cubePath } from "@/lib/cube";
import { fmtDate } from "@/lib/format";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { RoleBadge } from "@/components/RoleBadge";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";

export const dynamic = "force-dynamic";

// The cubes this user owns or belongs to that the viewer can read, most recently
// updated first (the server's order). Like the decks page, the profile fetch is the
// username lookup and the owner check, and both reads work signed out.
export default async function UserCubesPage({ params }: { params: { username: string } }) {
  const profile = await getProfile(params.username);
  if (!profile) notFound();
  const { user, is_self } = profile;

  const cubes = (await listUserCubes(user.username)) ?? [];

  return (
    <>
      <SessionAnnouncementBanners
        locations={is_self ? ["own_profile", "all_profiles"] : ["all_profiles"]}
      />
      <main className="container">
        <div>
          <p className="muted" style={{ margin: "0 0 0.15rem" }}>
            <Link href={`/${user.username}`}>{user.display_name}</Link>
          </p>
          <h1 style={{ margin: 0 }}>Cubes</h1>
        </div>

        {cubes.length === 0 ? (
          <p className="empty-prompt">
            {is_self ? (
              <>
                You are in no cubes yet. <Link href="/collections/new">Create one</Link>.
              </>
            ) : (
              "No cubes to show."
            )}
          </p>
        ) : (
          <div className="card" style={{ marginTop: "1rem", overflowX: "auto" }}>
            <table className="table-dense">
              <thead>
                <tr>
                  <th>Cube</th>
                  <th>Role</th>
                  {/* Visibility and Updated drop on a phone; both are on the cube's page. */}
                  <th className="hide-mobile">Visibility</th>
                  <th className="num">Decks</th>
                  <th className="hide-mobile">Updated</th>
                </tr>
              </thead>
              <tbody>
                {cubes.map(({ cube, role, deck_count }) => (
                  <tr key={cube.id}>
                    <td className="cell-truncate" title={cube.name}>
                      <Link href={cubePath(cube.id)}>{cube.name}</Link>
                    </td>
                    <td>
                      <RoleBadge role={role} />
                    </td>
                    <td className="hide-mobile">
                      <PrivacyBadge isPublic={cube.is_public} />
                    </td>
                    <td className="num">{deck_count}</td>
                    <td className="hide-mobile">{fmtDate(cube.updated_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </main>
    </>
  );
}
