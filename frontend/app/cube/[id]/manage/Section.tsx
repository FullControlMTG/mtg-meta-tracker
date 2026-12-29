import type { ReactNode } from "react";
import { Stack } from "@/components/layout";

// One manage section: its .section-head, then its card. The page's Stack spaces the
// sections; the card is the child so a section can make it a <form>.
export function Section({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <Stack as="section" gap="sm">
      <div className="section-head">
        <h2 className="section-title">{title}</h2>
      </div>
      {children}
    </Stack>
  );
}
