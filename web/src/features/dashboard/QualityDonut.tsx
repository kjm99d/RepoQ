import { useT } from "../../i18n";

export function QualityDonut({ value, label, muted = false }: { value: number; label: string; muted?: boolean }) {
  const t = useT();
  const safe = Math.max(0, Math.min(100, value));
  const radius = 42;
  const circumference = 2 * Math.PI * radius;
  const offset = circumference - (safe / 100) * circumference;
  return (
    <div className={`quality-donut ${muted ? "muted" : ""}`}>
      <svg viewBox="0 0 120 120" role="img" aria-label={`${t("dashboard.quality.answerSatisfaction")} ${label}`}>
        <circle className="donut-track" cx="60" cy="60" r={radius} />
        <circle className="donut-value" cx="60" cy="60" r={radius} strokeDasharray={circumference} strokeDashoffset={offset} />
      </svg>
      <div className="donut-center"><strong>{label}</strong><span>{t("dashboard.feedback.satisfaction")}</span></div>
    </div>
  );
}
