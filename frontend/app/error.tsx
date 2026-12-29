"use client";

import Link from "next/link";
import { useEffect } from "react";
import { Cluster, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./error.module.css";

// Without this boundary a client throw renders only "Application error: a
// client-side exception has occurred", with the cause reachable solely from the
// browser console. Show the message.
export default function Error({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <Stack as="main" className="container">
      <h1>Something went wrong</h1>
      <Stack className="card" gap="sm">
        <p className={styles.message}>{error.message || "Unknown error"}</p>
        {error.digest && (
          <p className={cx("muted", styles.digest)}>digest {error.digest}</p>
        )}
      </Stack>
      <Cluster gap="md">
        <button onClick={reset} className="button">
          Try again
        </button>
        <Link href="/" className="tap-target">
          Back to the meta
        </Link>
      </Cluster>
    </Stack>
  );
}
