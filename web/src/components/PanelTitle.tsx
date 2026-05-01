import { uiText } from "../lib/uiText";

export function PanelTitle({ title, subtitle }: { title: string; subtitle?: string }) {
  return <div className="panel-title"><h2>{uiText(title)}</h2>{subtitle && <p>{uiText(subtitle)}</p>}</div>;
}
