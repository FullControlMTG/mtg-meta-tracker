"use client";

import { apiPost } from "@/lib/api";
import { useSession } from "@/components/SessionProvider";

// Backs the Sign out item in the account menu (UserMenu).
export function useSignOut(): () => Promise<void> {
  const { refresh } = useSession();
  return async () => {
    try {
      await apiPost("/auth/logout");
    } catch {
      // ignore — refresh clears the client view regardless
    }
    // Re-reads the (now cleared) session, revalidates server pages, and
    // broadcasts the logout to the user's other tabs — no hard reload.
    await refresh();
  };
}
