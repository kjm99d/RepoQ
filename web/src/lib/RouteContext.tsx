import { createContext, useContext, type ReactNode } from "react";
import { useRoute } from "./useRoute";

type RouteContextValue = {
  path: string;
  search: string;
  navigate: (path: string) => void;
};

const RouteContext = createContext<RouteContextValue | null>(null);

export function RouteProvider({ children }: { children: ReactNode }) {
  const route = useRoute();
  return <RouteContext.Provider value={route}>{children}</RouteContext.Provider>;
}

export function useRouteContext(): RouteContextValue {
  const ctx = useContext(RouteContext);
  if (!ctx) throw new Error("useRouteContext must be used within RouteProvider");
  return ctx;
}
