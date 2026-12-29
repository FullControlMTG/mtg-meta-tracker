import type { ReactNode } from "react";
import { AutoGrid } from "./AutoGrid";

// Short fields side by side when there's room, stacked on a phone. Two fit from
// about 400px.
export function FieldRow({ children }: { children: ReactNode }) {
  return (
    <AutoGrid min="11rem" gap="md">
      {children}
    </AutoGrid>
  );
}
