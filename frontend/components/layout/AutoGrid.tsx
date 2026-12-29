import type { CSSProperties } from "react";
import { cx } from "@/lib/cx";
import type { Common, Gap } from "./types";
import gaps from "./gap.module.css";
import styles from "./AutoGrid.module.css";

// Responsive equal columns: as many as fit at `min` wide, one on a phone.
export function AutoGrid({
  as: Tag = "div",
  className,
  children,
  min,
  gap = "md",
}: Common & { min?: string; gap?: Gap }) {
  // The column minimum is a runtime value, so it travels as a custom property; the
  // default lives in the stylesheet.
  const style = min ? ({ "--auto-grid-min": min } as CSSProperties) : undefined;
  return (
    <Tag className={cx(styles.grid, gaps[gap], className)} style={style}>
      {children}
    </Tag>
  );
}
