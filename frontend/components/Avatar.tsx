import { avatarSrc } from "@/lib/avatars";

// A user's preset avatar as a circle. Decorative (alt=""): it always sits next to the
// name it belongs to. `flex: none` keeps it round when a long name squeezes its row.
export function Avatar({ avatar, size }: { avatar?: string | null; size: number }) {
  return (
    <img
      src={avatarSrc(avatar)}
      alt=""
      width={size}
      height={size}
      style={{
        width: size,
        height: size,
        flex: "none",
        borderRadius: "50%",
        border: "1px solid var(--border)",
        objectFit: "cover",
        verticalAlign: "middle",
      }}
    />
  );
}
