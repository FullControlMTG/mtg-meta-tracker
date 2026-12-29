import Link from "next/link";
import { AutoGrid, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

// The admin home: one box per admin area. Add a section by adding an entry here plus its
// page under app/admin/…; the grid grows to fit.
const sections = [
  {
    href: "/admin/users/manage",
    title: "Manage users",
    desc: "Change roles, delete accounts, reset passwords.",
  },
  {
    href: "/admin/users/add",
    title: "Add user",
    desc: "Create an account and hand over its first password.",
  },
  {
    href: "/admin/announcements",
    title: "Announcements",
    desc: "Site banners: text, color, who sees them and where, order.",
  },
];

export default function AdminHome() {
  return (
    <Stack as="main" className="container" gap="lg">
      <h1>Admin</h1>
      <AutoGrid min="15rem" gap="md">
        {sections.map((s) => (
          <Link key={s.href} href={s.href} className={cx("card", styles.section)}>
            <Stack gap="xs">
              <strong className={styles.title}>{s.title}</strong>
              <p className={cx("muted", styles.desc)}>{s.desc}</p>
            </Stack>
          </Link>
        ))}
      </AutoGrid>
    </Stack>
  );
}
