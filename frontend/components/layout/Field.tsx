import type { ReactNode } from "react";
import { Stack } from "./Stack";
import styles from "./Field.module.css";

// One labelled form control: label, control, then the optional hint and error. The
// caller gives the control the same id as `htmlFor`.
export function Field({
  label,
  htmlFor,
  hint,
  error,
  children,
}: {
  label: ReactNode;
  htmlFor: string;
  hint?: ReactNode;
  error?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Stack gap="xs">
      <label htmlFor={htmlFor} className={styles.label}>
        {label}
      </label>
      {children}
      {hint && <p className={styles.hint}>{hint}</p>}
      {error && (
        <p role="alert" className={styles.error}>
          {error}
        </p>
      )}
    </Stack>
  );
}
