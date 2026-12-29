import type { ReactNode } from "react";
import type { Profile } from "@/lib/api";
import { Avatar } from "@/components/Avatar";
import { Cluster, PageHeader, Stack } from "@/components/layout";
import styles from "./ProfileHeader.module.css";

// The top of a public profile: avatar, names, the free-text fields and social links.
// Pure markup, so the page renders it on the server for signed-out visitors; the
// owner's edit buttons come in through `actions`, which are the only client code.
export function ProfileHeader({
  profile,
  actions,
}: {
  profile: Profile;
  actions?: ReactNode;
}) {
  const { user } = profile;
  const { pronouns, location, social_links: links } = profile.profile;
  const facts = [pronouns, location].filter((v): v is string => !!v);

  return (
    <Cluster gap="md" align="start">
      <Avatar avatar={user.avatar} size={72} />
      <Stack gap="sm" className={styles.body}>
        <PageHeader
          title={user.display_name || user.username}
          meta={
            <>
              <span className={`muted ${styles.fact}`}>@{user.username}</span>
              {facts.map((f) => (
                <span key={f} className={`muted ${styles.fact}`}>
                  · {f}
                </span>
              ))}
              {user.role === "admin" && <span className="pill">admin</span>}
            </>
          }
          actions={actions || undefined}
        />
        {user.bio && <p className={styles.bio}>{user.bio}</p>}
        {links.length > 0 && (
          <Cluster as="ul" gap="xs" className={styles.links}>
            {links.map((l, i) => (
              <li key={i}>
                {/* Off-site, user-supplied links: a new tab, and no window.opener or
                    referrer handed to a page we don't control. */}
                <a
                  className={`chip ${styles.link}`}
                  href={l.url}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {l.label}
                </a>
              </li>
            ))}
          </Cluster>
        )}
      </Stack>
    </Cluster>
  );
}
