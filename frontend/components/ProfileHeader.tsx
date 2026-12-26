import type { ReactNode } from "react";
import type { Profile } from "@/lib/api";

const AVATAR = 72;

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
      <Avatar url={user.avatar_url} name={user.display_name || user.username} />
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

// The avatar image, or the name's first letter on a tinted disc when there is none.
// A plain <img>: avatars are arbitrary https hosts, which next/image would have to
// allowlist one by one.
function Avatar({ url, name }: { url?: string; name: string }) {
  const box = {
    width: AVATAR,
    height: AVATAR,
    flex: "none",
    borderRadius: "50%",
    border: "1px solid var(--border)",
  } as const;
  if (url) {
    return <img src={url} alt="" style={{ ...box, objectFit: "cover" }} />;
  }
  return (
    <div
      aria-hidden
      style={{
        ...box,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        background: "var(--grid)",
        color: "var(--text-secondary)",
        fontSize: "1.8rem",
        fontWeight: 600,
      }}
    >
      {name.trim().charAt(0).toUpperCase() || "?"}
    </div>
  );
}
