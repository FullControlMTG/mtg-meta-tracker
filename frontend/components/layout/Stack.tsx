import { cx } from "@/lib/cx";
import type { Common, Gap } from "./types";
import gaps from "./gap.module.css";
import styles from "./Stack.module.css";

// Vertical flow. Spacing between children is the gap, never their own margins.
export function Stack({
  as: Tag = "div",
  className,
  children,
  gap = "md",
}: Common & { gap?: Gap }) {
  return <Tag className={cx(styles.stack, gaps[gap], className)}>{children}</Tag>;
}
