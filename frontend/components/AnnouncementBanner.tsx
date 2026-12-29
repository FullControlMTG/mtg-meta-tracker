"use client";

import { useState } from "react";
import type { VisibleAnnouncement } from "@/lib/api";
import { announcementTextColor, dismiss } from "@/lib/announcements";
import { Markdown } from "@/components/Markdown";
import { cx } from "@/lib/cx";
import styles from "./AnnouncementBanner.module.css";

interface AnnouncementBannerProps {
  announcement: VisibleAnnouncement;
  onDismiss?: () => void;
  // The admin page's live preview: never touches localStorage, and shows ✕ only if
  // it is handed an onDismiss.
  preview?: boolean;
}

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
          <Markdown profile="banner" source={announcement.markdown} />
        </div>
        {showClose && (
          <button
            type="button"
            className={cx("announcement-banner-close", styles.close)}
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
