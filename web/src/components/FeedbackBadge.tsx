import { uiText } from "../lib/uiText";

export function FeedbackBadge({ rating }: { rating: number }) {
  if (rating > 0) return <span className="status-pill success">{uiText("좋아요")}</span>;
  if (rating < 0) return <span className="status-pill danger">{uiText("개선")}</span>;
  return <span className="status-pill neutral">{uiText("미평가")}</span>;
}
