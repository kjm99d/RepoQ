import { useT } from "../../i18n";
import type { ChartItem } from "./chartTypes";

export function HorizontalBars({ items, total }: { items: ChartItem[]; total: number }) {
  const t = useT();
  return (
    <div className="hbar-chart">
      {items.map(item => {
        const percent = Math.round((item.value / Math.max(1, total)) * 100);
        return (
          <div key={item.label} className="hbar-row">
            <div className="hbar-label"><span>{item.label}</span><strong>{t("dashboard.status.itemCount", { count: item.value })} · {percent}%</strong></div>
            <div className="hbar-track"><span className={item.tone} style={{ width: `${percent}%` }} /></div>
          </div>
        );
      })}
    </div>
  );
}
