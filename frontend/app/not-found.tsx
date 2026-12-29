import Link from "next/link";
import { Stack } from "@/components/layout";

// The root 404, for notFound() anywhere and for URLs no route matches. Without it
// an unmatched URL got Next's built-in /_not-found, and SessionProvider's
// mount-time router.refresh() on that page fell back to a full reload, which
// mounted SessionProvider again: a reload loop.
export default function NotFound() {
  return (
    <Stack as="main" className="container">
      <h1>Page not found</h1>
      <Link href="/" className="tap-target">
        Back to the meta
      </Link>
    </Stack>
  );
}
