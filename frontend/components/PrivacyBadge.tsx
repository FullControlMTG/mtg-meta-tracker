// "Public" or "Private", as a small pill beside a cube or deck name. Pure markup, so
// server components can render it without a client bundle.
export function PrivacyBadge({ isPublic }: { isPublic: boolean }) {
  return (
    <span
      className={`badge ${isPublic ? "badge-public" : "badge-private"}`}
      title={isPublic ? "Anyone can view this" : "Only members can view this"}
    >
      {isPublic ? "Public" : "Private"}
    </span>
  );
}
