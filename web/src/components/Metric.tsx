import { uiText } from "../lib/uiText";

export function Metric({ label, value, badge }: { label: string; value: string; badge?: "success" | "danger" | "neutral" }) {
  const nextValue = value ? uiText(value) : "-";
  return <div className="metric"><span>{uiText(label)}</span>{badge ? <strong className={`status-pill ${badge}`}>{nextValue}</strong> : <strong>{nextValue}</strong>}</div>;
}
