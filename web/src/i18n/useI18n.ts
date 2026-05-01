import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { type AppLanguage } from "./phrases";
import { getAppLanguage, languages, normalizeLanguage, setAppLanguage, translateText } from "./runtime";

type I18nContextValue = {
  lang: AppLanguage;
  languages: typeof languages;
  setLang: (lang: AppLanguage) => void;
  t: (text: string) => string;
};

export function useI18n(): I18nContextValue {
  const { i18n: instance } = useTranslation();
  const lang = normalizeLanguage(instance.resolvedLanguage || instance.language) ?? getAppLanguage();
  const setLang = useCallback((next: AppLanguage) => setAppLanguage(next), []);
  const t = useCallback((text: string) => translateText(text, lang), [lang]);
  return useMemo(() => ({ lang, languages, setLang, t }), [lang, setLang, t]);
}

