import { uiText } from "../lib/uiText";
import { statusLabel } from "../lib/statusLabel";

export function StatusBadge({ status, blocked }: { status: string; blocked: boolean }) {
  if (blocked) return <span className="status-pill danger">{uiText("차단")}</span>;
  const kind = status === "completed" ? "success" : status === "failed" ? "danger" : "neutral";
  return <span className={`status-pill ${kind}`}>{statusLabel(status)}</span>;
}
