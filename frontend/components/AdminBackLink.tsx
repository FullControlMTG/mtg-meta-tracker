"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { cx } from "@/lib/cx";
import styles from "./AdminBackLink.module.css";

// The "← Admin" link shown above every admin sub-page. It's a client component because
// the admin layout is a server component and can't read the pathname; on the admin home
// it would link to itself, so it renders nothing there (container included, so no empty
// spacer is left behind).
export function AdminBackLink() {
  const pathname = usePathname();
  if (pathname === "/admin" || pathname === "/admin/") return null;

  return (
    <div className={cx("container", styles.back)}>
      <p className="muted">
        <Link href="/admin">← Admin</Link>
      </p>
    </div>
  );
}
