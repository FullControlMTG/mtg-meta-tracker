import { cx } from "@/lib/cx";
import type { Common, Gap } from "./types";
import gaps from "./gap.module.css";
import styles from "./Cluster.module.css";

// A horizontal row that wraps onto more lines when it runs out of room.
export function Cluster({
  as: Tag = "div",
  className,
  children,
  gap = "sm",
  justify = "start",
  align = "center",
}: Common & {
  gap?: Gap;
  justify?: "start" | "between" | "end";
  align?: "center" | "baseline" | "start";
}) {
  return (
    <Tag
      className={cx(
        styles.cluster,
        gaps[gap],
        styles[`justify-${justify}`],
        styles[`align-${align}`],
        className,
      )}
    >
      {children}
    </Tag>
  );
}
