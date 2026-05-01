import { getAppLanguage } from "../i18n";

export function fmtDate(value?: string) {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  const lang = getAppLanguage();
  const locale = lang === "ja" ? "ja-JP" : lang === "en" ? "en-US" : "ko-KR";
  return new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit"
  }).format(date);
}
