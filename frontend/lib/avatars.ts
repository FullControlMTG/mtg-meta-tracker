// The preset avatars a user can pick, in picker order: Planeswalkers, Legends (named
// creatures and cards), Kindred, Mana. Keys are the backend's allowlist
// (domain.AvatarKeys) and must stay in step with it; the default is not a key but
// what a missing or unknown one renders as, so a key the frontend doesn't know yet
// degrades instead of breaking an image.
export type AvatarGroup = "planeswalker" | "legend" | "kindred" | "mana";

export interface AvatarOption {
  key: string;
  label: string;
  group: AvatarGroup;
  src: string;
}

const opt = (key: string, label: string, group: AvatarGroup): AvatarOption => ({
  key,
  label,
  group,
  src: `/avatars/${key}.svg`,
});

export const AVATARS: AvatarOption[] = [
  opt("ral", "Ral", "planeswalker"),
  opt("liliana", "Liliana", "planeswalker"),
  opt("nissa", "Nissa", "planeswalker"),
  opt("teferi", "Teferi", "planeswalker"),
  opt("ajani", "Ajani", "planeswalker"),
  opt("nezahal", "Nezahal", "legend"),
  opt("emrakul", "Emrakul", "legend"),
  opt("ulamog", "Ulamog", "legend"),
  opt("kozilek", "Kozilek", "legend"),
  opt("zhulodok", "Zhulodok", "legend"),
  opt("gitrog", "Gitrog", "legend"),
  opt("serra-angel", "Serra Angel", "legend"),
  opt("solemn-simulacrum", "Simulacrum", "legend"),
  opt("elesh-norn", "Elesh Norn", "legend"),
  opt("jin-gitaxias", "Jin-Gitaxias", "legend"),
  opt("sheoldred", "Sheoldred", "legend"),
  opt("urabrask", "Urabrask", "legend"),
  opt("vorinclex", "Vorinclex", "legend"),
  opt("admiral-brass", "Admiral Brass", "legend"),
  opt("merfolk", "Merfolk", "kindred"),
  opt("zombie", "Zombie", "kindred"),
  opt("goblin", "Goblin", "kindred"),
  opt("elf", "Elf", "kindred"),
  opt("cat", "Cat", "kindred"),
  opt("dog", "Dog", "kindred"),
  opt("robot", "Robot", "kindred"),
  opt("mana-w", "White", "mana"),
  opt("mana-u", "Blue", "mana"),
  opt("mana-b", "Black", "mana"),
  opt("mana-r", "Red", "mana"),
  opt("mana-g", "Green", "mana"),
  opt("mana-c", "Colorless", "mana"),
];

export const DEFAULT_AVATAR_SRC = "/avatars/default.svg";

export function avatarSrc(key?: string | null): string {
  return AVATARS.find((a) => a.key === key)?.src ?? DEFAULT_AVATAR_SRC;
}
