import { redirect } from "next/navigation";

// Kept so old links to /invites (bookmarks, InviteBanner) still land on the inbox.
export default function InvitesPage() {
  redirect("/inbox");
}
