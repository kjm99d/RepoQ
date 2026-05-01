import { useMemo } from "react";
import { getAppLanguage, translateText, useI18n } from "../i18n";

export const appName = "RepoQ";
export const uiText = (text: string) => translateText(text, getAppLanguage());

export type UILabels = Record<string, string>;

export function translateLabelSet<T extends UILabels>(source: T, lang = getAppLanguage()): T {
  return (Object.keys(source) as Array<keyof T>).reduce((acc, key) => {
    const value = source[key] ?? "";
    acc[key] = translateText(value, lang) as T[typeof key];
    return acc;
  }, {} as T);
}

export function useUILabels<T extends UILabels>(source: T): T {
  const { lang } = useI18n();
  return useMemo(() => translateLabelSet(source, lang), [source, lang]);
}
