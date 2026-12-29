"use client";

import styles from "./global-error.module.css";

// Last-resort boundary: a throw in the root layout itself never reaches app/error.tsx,
// and global-error replaces the whole document, so it must ship its own html/body.
export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="en">
      <body className={styles.body}>
        <main className={styles.main}>
          <h1>Something went wrong</h1>
          <p className={styles.message}>{error.message || "Unknown error"}</p>
          <button onClick={reset}>Try again</button>
        </main>
      </body>
    </html>
  );
}
