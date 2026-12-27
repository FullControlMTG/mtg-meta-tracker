import { redirect } from "next/navigation";
import { apiGetOptional, type PublicUser } from "@/lib/api";
import { AdminBackLink } from "@/components/AdminBackLink";

// Server-side gate for the whole /admin/* tree. The /auth/me fetch is the backend
// check — a non-admin (or anon) is redirected before any admin page HTML is produced.
// The admin *actions* are independently enforced by requireAdmin on the API, so this is
// the page-level half of a defense in depth, not the only guard.
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  const me = await apiGetOptional<PublicUser>("/auth/me", 0);
  if (!me || me.role !== "admin") redirect("/");

  return (
    <>
      <AdminBackLink />
      {children}
    </>
  );
}
