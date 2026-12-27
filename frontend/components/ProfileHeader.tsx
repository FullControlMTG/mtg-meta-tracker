import type { ReactNode } from "react";
import type { Profile } from "@/lib/api";
import { Avatar } from "@/components/Avatar";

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
    <header style={{ display: "flex", gap: "1.1rem", alignItems: "flex-start" }}>
      <Avatar avatar={user.avatar} size={72} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <div
          style={{
            display: "flex",
            flexWrap: "wrap",
            alignItems: "center",
            justifyContent: "space-between",
            gap: "0.5rem",
          }}
        >
          <h1 style={{ margin: 0 }}>{user.display_name || user.username}</h1>
          {actions && (
            <div style={{ display: "flex", flexWrap: "wrap", gap: "0.5rem" }}>{actions}</div>
          )}
        </div>
        <p className="muted" style={{ margin: "0.2rem 0 0" }}>
          @{user.username}
          {facts.map((f) => (
            <span key={f}> · {f}</span>
          ))}
          {user.role === "admin" && (
            <span className="pill" style={{ marginLeft: 8 }}>
              admin
            </span>
          )}
        </p>
        {user.bio && (
          <p style={{ margin: "0.6rem 0 0", whiteSpace: "pre-line" }}>{user.bio}</p>
        )}
        {links.length > 0 && (
          <ul
            style={{
              listStyle: "none",
              padding: 0,
              margin: "0.6rem 0 0",
              display: "flex",
              flexWrap: "wrap",
              gap: "0.4rem",
            }}
          >
            {links.map((l, i) => (
              <li key={i}>
                {/* Off-site, user-supplied links: a new tab, and no window.opener or
                    referrer handed to a page we don't control. */}
                <a
                  className="chip"
                  href={l.url}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {l.label}
                </a>
              </li>
            ))}
          </ul>
        )}
      </div>
    </header>
  );
}

