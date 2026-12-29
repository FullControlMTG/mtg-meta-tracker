import type { ReactNode } from "react";
import { Cluster } from "./Cluster";
import { Stack } from "./Stack";
import styles from "./PageHeader.module.css";

// A page's title block: the h1 on its own line, then the meta row, any extra content
// (a deck's collection chips), then the actions row. An omitted slot renders nothing.
export function PageHeader({
  title,
  meta,
  actions,
  children,
}: {
  title: ReactNode;
  meta?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <Stack as="header" gap="sm">
      <h1 className={styles.title}>{title}</h1>
      {meta && <Cluster>{meta}</Cluster>}
      {children}
      {actions && <Cluster>{actions}</Cluster>}
    </Stack>
  );
}
