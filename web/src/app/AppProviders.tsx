import type { ReactNode } from "react";
import { I18nProvider } from "../i18n";
import { DialogProvider } from "../components/Modal";
import { RouteProvider } from "../lib/RouteContext";
import { UserProvider } from "../auth/UserContext";

export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <I18nProvider>
      <DialogProvider>
        <RouteProvider>
          <UserProvider>{children}</UserProvider>
        </RouteProvider>
      </DialogProvider>
    </I18nProvider>
  );
}
