import koDict from "./locales/ko.json";
import enDict from "./locales/en.json";
import jaDict from "./locales/ja.json";

export type AppLanguage = "ko" | "en" | "ja";

export type PhraseMap = Record<string, { en: string; ja: string }>;

export type LocaleValue = string | { [key: string]: LocaleValue };
export type LocaleDict = Record<string, LocaleValue>;

export const koLocale = koDict as LocaleDict;
export const enLocale = enDict as LocaleDict;
export const jaLocale = jaDict as LocaleDict;

function buildPhraseMap(): PhraseMap {
  const out: PhraseMap = {};
  for (const [key, value] of Object.entries(koLocale)) {
    if (typeof value !== "string") continue;
    const en = enLocale[key];
    const ja = jaLocale[key];
    out[key] = {
      en: typeof en === "string" ? en : key,
      ja: typeof ja === "string" ? ja : key
    };
  }
  return out;
}

export const phrases: PhraseMap = buildPhraseMap();
