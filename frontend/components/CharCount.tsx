import { cx } from "@/lib/cx";
import styles from "./CharCount.module.css";

// A text field's "n / max" counter, red once the text is over the limit. The caller
// passes its own count so each field measures the way its server does. Point the
// field's aria-describedby at `id`.
export function CharCount({ id, length, max }: { id: string; length: number; max: number }) {
  return (
    <p id={id} className={cx("muted", styles.count, length > max && styles.over)}>
      {length} / {max}
    </p>
  );
}
