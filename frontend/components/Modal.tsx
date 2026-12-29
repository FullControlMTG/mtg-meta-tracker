"use client";

import { useEffect, useId, useRef } from "react";
import type { ReactNode } from "react";
import { cx } from "./layout/types";
import styles from "./Modal.module.css";

// A centered dialog over a dimmed page. Escape and a click on the backdrop close it,
// the same two exits the user menu has — a modal only its own button dismisses traps
// the pointer. Rendered in place (no portal): the backdrop is `position: fixed` with a
// z-index above the nav, so where it sits in the tree doesn't matter.
//
// `variant="sheet"` is for reading rather than answering: a wide, tall panel whose body
// scrolls, over a blurred page (a deck primer over its decklist). On a phone it fills
// the screen, with the header and close button fixed above the scrolling body.
export function Modal({
  open,
  onClose,
  title,
  children,
  footer,
  variant = "dialog",
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
  // Action buttons, right-aligned under the body.
  footer?: ReactNode;
  variant?: "dialog" | "sheet";
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  const titleId = useId();
  // Read through a ref so the effect below depends on `open` alone. Callers pass an
  // inline onClose, and re-running the effect on every parent render would pull focus
  // out of whatever field inside the dialog the user is typing in.
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onCloseRef.current();
    document.addEventListener("keydown", onKey);
    // Move focus in, so a keyboard user's next Tab lands inside the dialog rather than
    // behind it, and put it back where it was on close.
    const prev = document.activeElement as HTMLElement | null;
    panelRef.current?.focus();
    return () => {
      document.removeEventListener("keydown", onKey);
      prev?.focus?.();
    };
  }, [open]);

  if (!open) return null;
  const sheet = variant === "sheet";
  return (
    <div
      className={cx(styles.backdrop, sheet && styles.backdropSheet)}
      onMouseDown={(e) => {
        // Only a press that starts on the backdrop itself: a text selection dragged
        // out of the panel must not close it.
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className={cx(styles.panel, sheet && styles.sheet)}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        ref={panelRef}
      >
        <div className={styles.header}>
          <h2 id={titleId} className={styles.title}>
            {title}
          </h2>
          <button
            type="button"
            className={styles.close}
            aria-label="Close"
            onClick={onClose}
          >
            ×
          </button>
        </div>
        <div className={styles.body}>{children}</div>
        {footer && <div className={styles.footer}>{footer}</div>}
      </div>
    </div>
  );
}
