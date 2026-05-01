import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api } from "../api";
import { useRouteContext } from "../lib/RouteContext";
import type { User } from "../types";

type UserContextValue = {
  me: User | null;
  checking: boolean;
  setMe: (user: User | null) => void;
  refetchMe: () => Promise<void>;
};

const UserContext = createContext<UserContextValue | null>(null);

export function UserProvider({ children }: { children: ReactNode }) {
  const { path } = useRouteContext();
  const [me, setMe] = useState<User | null>(null);
  const [checking, setChecking] = useState(true);

  const refetchMe = useCallback(async () => {
    try {
      const user = await api<User>("/api/me");
      setMe(user);
    } catch {
      setMe(null);
    }
  }, []);

  useEffect(() => {
    if (path === "/login") {
      setChecking(false);
      return;
    }
    let cancelled = false;
    setChecking(true);
    api<User>("/api/me")
      .then(user => { if (!cancelled) setMe(user); })
      .catch(() => { if (!cancelled) setMe(null); })
      .finally(() => { if (!cancelled) setChecking(false); });
    return () => { cancelled = true; };
  }, [path]);

  return (
    <UserContext.Provider value={{ me, checking, setMe, refetchMe }}>
      {children}
    </UserContext.Provider>
  );
}

export function useUser(): UserContextValue {
  const ctx = useContext(UserContext);
  if (!ctx) throw new Error("useUser must be used within UserProvider");
  return ctx;
}

export function useRequireUser(): User {
  const { me } = useUser();
  if (!me) throw new Error("useRequireUser called without an authenticated user");
  return me;
}
