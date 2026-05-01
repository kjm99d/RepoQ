import { useEffect, type ReactNode } from "react";
import { I18nextProvider } from "react-i18next";
import { detectInitialLanguage, i18n, normalizeLanguage, storageKey } from "./runtime";
import { useI18n } from "./useI18n";

export function I18nProvider({ children }: { children: ReactNode }) {
  return (
    <I18nextProvider i18n={i18n}>
      <I18nRuntime>{children}</I18nRuntime>
    </I18nextProvider>
  );
}

function I18nRuntime({ children }: { children: ReactNode }) {
  const { lang } = useI18n();
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key === storageKey) {
        const lang = normalizeLanguage(event.newValue);
        void i18n.changeLanguage(lang ?? detectInitialLanguage());
      }
    };
    window.addEventListener("storage", onStorage);
    return () => {
      window.removeEventListener("storage", onStorage);
    };
  }, []);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  return <>{children}</>;
}
