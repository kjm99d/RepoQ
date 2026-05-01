import type { AppLanguage } from "../phrases";

export type NonKoLanguage = Exclude<AppLanguage, "ko">;

export function pluralForm(lang: NonKoLanguage, count: number): "one" | "other" {
  if (lang === "en") return count === 1 ? "one" : "other";
  return "other";
}

export type PatternReplacer = (match: string, ...captures: string[]) => string;

export type Pattern = {
  pattern: RegExp;
  replace: (lang: NonKoLanguage) => string | PatternReplacer;
};

export function applyPatterns(input: string, lang: NonKoLanguage, patterns: Pattern[]): string {
  let out = input;
  for (const { pattern, replace } of patterns) {
    const replacement = replace(lang);
    if (typeof replacement === "string") {
      out = out.replace(pattern, replacement);
    } else {
      out = out.replace(pattern, replacement as (substring: string, ...args: string[]) => string);
    }
  }
  return out;
}
