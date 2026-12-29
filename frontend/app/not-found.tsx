import Link from "next/link";
import { Stack } from "@/components/layout";

// The root 404, rendered for notFound() anywhere so it keeps Nav and Footer. It does
// not stop the reload loop on its own: that needs [username]/[...rest]/page.tsx.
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
