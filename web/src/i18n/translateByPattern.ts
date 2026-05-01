import type { AppLanguage } from "./phrases";
import { applyPatterns, pluralForm, type NonKoLanguage } from "./patterns/types";
import { rangePatterns } from "./patterns/ranges";
import { teamPatterns } from "./patterns/teams";
import { countPatterns, countPatternsGlobal } from "./patterns/counts";

export { pluralForm };

const anchoredPipeline = [
  ...rangePatterns,
  ...teamPatterns,
  ...countPatterns,
];

const globalPipeline = [
  ...countPatternsGlobal,
];

export function translateByPattern(text: string, lang: Exclude<AppLanguage, "ko">): string {
  const tagged = lang as NonKoLanguage;
  let out = applyPatterns(text, tagged, anchoredPipeline);
  out = applyPatterns(out, tagged, globalPipeline);
  return out;
}
