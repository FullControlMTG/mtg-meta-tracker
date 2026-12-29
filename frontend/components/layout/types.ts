import type { ElementType, ReactNode } from "react";

// One step of the spacing scale; each maps onto a --space-* token in globals.css.
export type Gap = "xs" | "sm" | "md" | "lg" | "xl";

export type Common = {
  as?: ElementType;
  className?: string;
  children: ReactNode;
};

// Joins class names, dropping the empty ones, so an omitted className adds nothing.
export function cx(...names: (string | false | undefined)[]): string {
  return names.filter(Boolean).join(" ");
}
