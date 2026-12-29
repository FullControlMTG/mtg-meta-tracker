"use client";

import { useId, useState, type KeyboardEvent, type ReactNode } from "react";
import { Field } from "@/components/layout";
import styles from "./FeatureCardPicker.module.css";

export interface FeatureCardOption {
  value: string;
  label: string;
}

// How many matches the type-ahead lists at once. A 540-card pool would otherwise
// render a listbox taller than the page for a one-letter query.
const MAX_SUGGESTIONS = 8;

// The ordered 0–`max` pick list for a tile's art: picks in order with move/remove
// controls, and a type-ahead (an ARIA 1.2 combobox) over the options not yet picked.
// Controlled: `value` is the picks in order, and every change goes through onChange.
// `hint` and `error` render under the field, through Field's slots.
export function FeatureCardPicker({
  options,
  value,
  onChange,
  max = 3,
  label = "Featured cards",
  hint,
  error,
}: {
  options: FeatureCardOption[];
  value: string[];
  onChange: (next: string[]) => void;
  max?: number;
  label?: string;
  hint?: ReactNode;
  error?: ReactNode;
}) {
  const baseId = useId();
  const inputId = `${baseId}-input`;
  const listId = `${baseId}-list`;
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);

  const labelOf = new Map(options.map((o) => [o.value, o.label]));
  const full = value.length >= max;
  const q = query.trim().toLowerCase();
  const matches = full
    ? []
    : options
        .filter((o) => !value.includes(o.value) && o.label.toLowerCase().includes(q))
        .slice(0, MAX_SUGGESTIONS);
  const expanded = open && matches.length > 0;
  const activeIdx = Math.min(active, matches.length - 1);

  const add = (v: string) => {
    if (full || value.includes(v)) return;
    onChange([...value, v]);
    setQuery("");
    setActive(0);
  };
  const remove = (i: number) => onChange(value.filter((_, j) => j !== i));
  const move = (i: number, by: number) => {
    const next = [...value];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    onChange(next);
  };

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setOpen(true);
      setActive(matches.length ? (activeIdx + 1) % matches.length : 0);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setOpen(true);
      setActive(matches.length ? (activeIdx - 1 + matches.length) % matches.length : 0);
    } else if (e.key === "Enter") {
      // Always swallowed: inside a deck form, Enter here must pick, not submit.
      e.preventDefault();
      if (expanded) add(matches[activeIdx].value);
    } else if (e.key === "Escape" && expanded) {
      e.preventDefault();
      setOpen(false);
    } else if (e.key === "Backspace" && query === "" && value.length > 0) {
      remove(value.length - 1);
    }
  }

  return (
    <Field
      htmlFor={inputId}
      label={
        <>
          {label}{" "}
          <span className="muted">
            {value.length}/{max}
          </span>
        </>
      }
      hint={hint}
      error={error}
    >
      {value.length > 0 && (
        <ol className={styles.picks} aria-label={`${label}, in order`}>
          {value.map((v, i) => {
            const name = labelOf.get(v) ?? v;
            return (
              <li key={v} className={styles.pick}>
                <span className={styles.name} title={name}>
                  {name}
                </span>
                <button
                  type="button"
                  className={styles.btn}
                  aria-label={`Move ${name} left`}
                  disabled={i === 0}
                  onClick={() => move(i, -1)}
                >
                  ←
                </button>
                <button
                  type="button"
                  className={styles.btn}
                  aria-label={`Move ${name} right`}
                  disabled={i === value.length - 1}
                  onClick={() => move(i, 1)}
                >
                  →
                </button>
                <button
                  type="button"
                  className={styles.btn}
                  aria-label={`Remove ${name}`}
                  onClick={() => remove(i)}
                >
                  ✕
                </button>
              </li>
            );
          })}
        </ol>
      )}
      <div className={styles.field}>
        <input
          id={inputId}
          type="text"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={expanded}
          aria-controls={listId}
          aria-activedescendant={expanded ? `${listId}-${activeIdx}` : undefined}
          autoComplete="off"
          disabled={full}
          placeholder={full ? `${max} of ${max} picked` : "Type a card name…"}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
            setActive(0);
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onKeyDown={onKeyDown}
        />
        <ul id={listId} role="listbox" className={styles.options} hidden={!expanded}>
          {matches.map((o, i) => (
            <li
              key={o.value}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === activeIdx}
              className={styles.option}
              // mousedown, not click: click lands after the input's blur has closed
              // the list.
              onMouseDown={(e) => {
                e.preventDefault();
                add(o.value);
              }}
              onMouseEnter={() => setActive(i)}
            >
              {o.label}
            </li>
          ))}
        </ul>
      </div>
    </Field>
  );
}
