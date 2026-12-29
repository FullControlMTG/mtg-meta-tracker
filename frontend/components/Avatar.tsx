import { avatarSrc } from "@/lib/avatars";
import styles from "./Avatar.module.css";

// A user's preset avatar as a circle. Decorative (alt=""): it always sits next to the
// name it belongs to. `flex: none` keeps it round when a long name squeezes its row.
export function Avatar({ avatar, size }: { avatar?: string | null; size: number }) {
  return (
    <img
      src={avatarSrc(avatar)}
      alt=""
      width={size}
      height={size}
      className={styles.avatar}
      // The size is the caller's: 20px in a byline, larger on a profile.
      style={{ width: size, height: size }}
    />
  );
}
