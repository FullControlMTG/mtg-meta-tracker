import { redirect } from "next/navigation";

// The invites page became the inbox (cube invites plus system messages).
export default function InvitesPage() {
  redirect("/inbox");
}
