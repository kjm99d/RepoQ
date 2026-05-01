import { uiText } from "./uiText";

export function feedbackLabel(rating: number) {
  if (rating > 0) return uiText("좋아요");
  if (rating < 0) return uiText("개선 필요");
  return uiText("미평가");
}
