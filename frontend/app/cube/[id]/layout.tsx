import Link from "next/link";
import { notFound } from "next/navigation";
import { apiGetOptional, type CubeView } from "@/lib/api";
import { CubeTabs } from "@/components/CubeTabs";
import { CubeAnnouncementBanners } from "@/components/CubeAnnouncementBanners";
import { CubeManageLink } from "@/components/CubeManageLink";
import { ObjectEngagement } from "@/components/ObjectEngagement";
import { PrivacyBadge } from "@/components/PrivacyBadge";
import { PageHeader, Stack } from "@/components/layout";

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
      <Stack className="container" gap="lg">
        <Stack gap="md">
          <Stack gap="xs">
            <p className="muted">
              <Link href="/">← Dashboard</Link>
            </p>
            {/* The engagement row and Manage share the actions row, so it is never
                empty: Manage renders nothing for a non-manager, and an empty row would
                still cost a gap. */}
            <PageHeader
              title={
                <>
                  {view.cube.name} <PrivacyBadge isPublic={view.cube.is_public} />
                </>
              }
              actions={
                <>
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
                  <CubeManageLink
                    cubeId={params.id}
                    ownerId={view.cube.owner_id}
                    viewerRole={view.viewer_role}
                  />
                </>
              }
            />
          </Stack>
          <CubeTabs cubeId={params.id} />
        </Stack>

        {children}
      </Stack>
    </>
  );
}
