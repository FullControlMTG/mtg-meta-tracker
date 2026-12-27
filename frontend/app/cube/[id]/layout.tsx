import Link from "next/link";
import { notFound } from "next/navigation";
import { apiGetOptional, type CubeView } from "@/lib/api";
import { CubeTabs } from "@/components/CubeTabs";
import { CubeAnnouncementBanners } from "@/components/CubeAnnouncementBanners";
import { CubeManageLink } from "@/components/CubeManageLink";
import { ObjectEngagement } from "@/components/ObjectEngagement";
import { PrivacyBadge } from "@/components/PrivacyBadge";

// The chrome shared by every page inside a cube: the cube's name and privacy badge, a
// Manage button (for owner/admin), and the tab bar. Switching cubes is done from the
// dashboard now, not a header dropdown. Fetching the cube here is also the access gate —
// the backend 404s a private cube to a non-member (signed out included), so
// apiGetOptional returns null and we notFound(). A public cube renders for anyone; the
// layout deliberately doesn't fetch /auth/me, whose 401 would bounce a signed-out
// visitor to the landing. The engagement row lives here too, so its one recorded view
// per visit doesn't re-fire as the viewer switches tabs.
export default async function CubeLayout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: { id: string };
}) {
  const view = await apiGetOptional<CubeView>(`/cubes/${params.id}`, 0);
  if (!view) notFound();

  return (
    <>
      {/* Above the cube header, for every tab; it picks the locations by path. */}
      <CubeAnnouncementBanners />
      <div className="container">
        <div
          style={{
            display: "flex",
            alignItems: "baseline",
            justifyContent: "space-between",
            gap: "1rem",
            flexWrap: "wrap",
          }}
        >
          <div>
            <p className="muted" style={{ margin: "0 0 0.15rem" }}>
              <Link href="/">← Dashboard</Link>
            </p>
            <h1 style={{ margin: 0 }}>
              {view.cube.name} <PrivacyBadge isPublic={view.cube.is_public} />
            </h1>
            <div style={{ marginTop: "0.25rem" }}>
              <ObjectEngagement
                kind="cube"
                id={params.id}
                ownerId={view.cube.owner_id}
                engagement={{
                  view_count: view.view_count,
                  star_count: view.star_count,
                  starred: view.starred,
                }}
              />
            </div>
          </div>
          <CubeManageLink cubeId={params.id} ownerId={view.cube.owner_id} />
        </div>

        <CubeTabs cubeId={params.id} />

        {children}
      </div>
    </>
  );
}
