import { type AppLanguage } from "./phrases";
import { useI18n } from "./useI18n";
import { useT } from "./t";

export function LanguageSwitcher({ compact = false }: { compact?: boolean }) {
  const { lang, setLang, languages } = useI18n();
  const t = useT();
  return (
    <label className={`language-switcher ${compact ? "compact" : ""}`} data-i18n-skip>
      <span>{lang === "ko" ? "다국어" : lang === "ja" ? "言語" : "Language"}</span>
      <select value={lang} onChange={event => setLang(event.target.value as AppLanguage)} aria-label={t("shell.languageSelectAria")}>
        {languages.map(item => <option key={item.value} value={item.value}>{item.native}</option>)}
      </select>
    </label>
  );
}
