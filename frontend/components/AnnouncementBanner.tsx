"use client";

import { useState } from "react";
import Markdown, { type Components } from "react-markdown";
import type { VisibleAnnouncement } from "@/lib/api";
import { announcementTextColor, dismiss } from "@/lib/announcements";

interface AnnouncementBannerProps {
  announcement: VisibleAnnouncement;
  onDismiss?: () => void;
  // The admin page's live preview: never touches localStorage, and shows ✕ only if
  // it is handed an onDismiss.
  preview?: boolean;
}

// Images stay out to keep a banner small; raw HTML is skipped outright (and there is
// deliberately no rehype-raw), and react-markdown's default URL sanitizer neutralises
// javascript: and other unsafe link targets.
const DISALLOWED = ["img"];

// A banner heading is just bold banner text: the page keeps its one h1, and a "# Hi"
// can't make the banner tall or out-rank the page's own headings.
const BannerHeading: Components["h1"] = ({ children }) => (
  <p className="announcement-banner-heading">{children}</p>
);
const COMPONENTS: Components = {
  h1: BannerHeading,
  h2: BannerHeading,
  h3: BannerHeading,
  h4: BannerHeading,
  h5: BannerHeading,
  h6: BannerHeading,
};

export function AnnouncementBanner({
  announcement,
  onDismiss,
  preview,
}: AnnouncementBannerProps) {
  const [hidden, setHidden] = useState(false);
  if (hidden) return null;

  const showClose = !preview || onDismiss !== undefined;
  const close = () => {
    if (!preview) dismiss(announcement);
    if (onDismiss) onDismiss();
    else setHidden(true);
  };

  return (
    <div
      className={preview ? "announcement-banner is-preview" : "announcement-banner"}
      role="status"
      style={{
        background: announcement.color,
        color: announcementTextColor(announcement.color),
      }}
    >
      {/* The colour is full-bleed; this keeps the text in the page's 1040px column. */}
      <div className="announcement-banner-inner">
        <div className="announcement-banner-body">
          <Markdown skipHtml disallowedElements={DISALLOWED} components={COMPONENTS}>
            {announcement.markdown}
          </Markdown>
        </div>
        {showClose && (
          <button
            type="button"
            className="announcement-banner-close"
            aria-label="Dismiss announcement"
            onClick={close}
          >
            ✕
          </button>
        )}
      </div>
    </div>
  );
}
