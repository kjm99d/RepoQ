import { uiText } from "./uiText";

export function statusLabel(status: string) {
  if (status === "completed") return uiText("완료");
  if (status === "failed") return uiText("실패");
  if (status === "running") return uiText("처리 중");
  return status || "-";
}
