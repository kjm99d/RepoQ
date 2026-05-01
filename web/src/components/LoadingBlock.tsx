import { uiText } from "../lib/uiText";
import { Spinner } from "./Spinner";

export function LoadingBlock({ label }: { label: string }) {
  return <div className="loading-block" role="status"><Spinner /> <span>{uiText(label)}</span></div>;
}
