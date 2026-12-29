"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { apiPost, type PublicUser } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";
import { CardMarqueeBackground } from "@/components/CardMarqueeBackground";
import { SessionAnnouncementBanners } from "@/components/SessionAnnouncementBanners";
import { Field, Stack } from "@/components/layout";
import { cx } from "@/lib/cx";
import styles from "./page.module.css";

export default function LoginPage() {
  const router = useRouter();
  const { setMe, refresh } = useSession();
  const [login, setLogin] = useState("");
  const [password, setPassword] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      const user = await apiPost<PublicUser>("/auth/login", { login, password });
      // Optimistically flip the nav, then refresh (re-reads session, revalidates
      // server pages, broadcasts to the user's other tabs) and navigate home.
      setMe(user);
      await refresh();
      router.push("/");
    } catch (e) {
      setErr(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <SessionAnnouncementBanners locations={["login"]} />
      {/* The marquee is fixed, so it sits out of the Stack's flow and takes no gap. */}
      <Stack as="main" className={cx("container login-shell", styles.shell)}>
        <CardMarqueeBackground />
        <h1 className={styles.above}>Sign in</h1>
        {/* Stack passes no event props, so the form wraps it. */}
        <form onSubmit={submit} className="card login-card">
          <Stack>
            <Field label="Username or email" htmlFor="login">
              <input
                id="login"
                value={login}
                onChange={(e) => setLogin(e.target.value)}
                autoComplete="username"
                required
              />
            </Field>
            <Field label="Password" htmlFor="password">
              <input
                id="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="current-password"
                required
              />
            </Field>
            {err && <p className={styles.error}>{err}</p>}
            <button className={cx("button", styles.submit)} disabled={busy}>
              {busy ? "Signing in…" : "Sign in"}
            </button>
          </Stack>
        </form>
        <p className={cx("muted", styles.note, styles.above)}>
          There is no sign-up. Ask an admin to create an account for you.
        </p>
      </Stack>
    </>
  );
}
