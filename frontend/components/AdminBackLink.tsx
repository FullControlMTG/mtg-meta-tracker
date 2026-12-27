"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

// The "← Admin" link shown above every admin sub-page. It's a client component because
// the admin layout is a server component and can't read the pathname; on the admin home
// it would link to itself, so it renders nothing there (container included, so no empty
// spacer is left behind).
export function AdminBackLink() {
  const pathname = usePathname();
  if (pathname === "/admin" || pathname === "/admin/") return null;

  return (
    <div className="container" style={{ paddingBottom: 0 }}>
      <p className="muted" style={{ margin: "0.5rem 0 0" }}>
        <Link href="/admin">← Admin</Link>
      </p>
    </div>
  );
}
