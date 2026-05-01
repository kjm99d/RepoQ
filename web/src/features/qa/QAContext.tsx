import { createContext, useContext, type ReactNode } from "react";
import type { TFunction } from "../../i18n";

type QAContextValue = {
  t: TFunction;
  onFeedback: (runID: number, rating: number, comment: string) => void;
};

const QAContext = createContext<QAContextValue | null>(null);

export function QAContextProvider({ value, children }: { value: QAContextValue; children: ReactNode }) {
  return <QAContext.Provider value={value}>{children}</QAContext.Provider>;
}

export function useQAContext(): QAContextValue {
  const ctx = useContext(QAContext);
  if (!ctx) throw new Error("useQAContext must be used within <QAContextProvider>");
  return ctx;
}
