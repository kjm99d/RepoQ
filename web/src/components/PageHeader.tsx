import { uiText } from "../lib/uiText";

export function PageHeader({ eyebrow, title, subtitle }: { eyebrow?: string; title: string; subtitle: string }) {
  return <header className="page-header"><div>{eyebrow && <span className="eyebrow">{uiText(eyebrow)}</span>}<h1>{uiText(title)}</h1><p>{uiText(subtitle)}</p></div></header>;
}
