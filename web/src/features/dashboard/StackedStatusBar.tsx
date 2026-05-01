import { useT } from "../../i18n";
import type { ChartItem } from "./chartTypes";

export function StackedStatusBar({ items }: { items: ChartItem[] }) {
  const t = useT();
  const total = Math.max(1, items.reduce((sum, item) => sum + item.value, 0));
  return (
    <div className="stacked-chart">
      <div className="stacked-track" aria-label={t("dashboard.status.statusDistribution")}>
        {items.map(item => {
          const percent = item.percent ?? Math.round((item.value / total) * 100);
          return <span key={item.label} className={`stacked-segment ${item.tone}`} style={{ width: `${Math.max(item.value ? 5 : 0, percent)}%` }} title={t("dashboard.status.itemTitle", { label: item.label, count: item.value })} />;
        })}
      </div>
      <div className="chart-legend">
        {items.map(item => <span key={item.label} className={item.tone}><b />{item.label}<strong>{t("dashboard.status.itemCount", { count: item.value })}</strong></span>)}
      </div>
    </div>
  );
}
