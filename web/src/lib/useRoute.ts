import { useEffect, useState } from "react";

function applyRouteSideEffects() {
  window.scrollTo({ top: 0, behavior: "instant" as ScrollBehavior });
  const main = document.querySelector<HTMLElement>("main[tabindex]");
  main?.focus();
}

export function useRoute() {
  const [route, setRoute] = useState(() => ({ path: location.pathname, search: location.search }));
  useEffect(() => {
    const onPop = () => {
      setRoute({ path: location.pathname, search: location.search });
      applyRouteSideEffects();
    };
    addEventListener("popstate", onPop);
    return () => removeEventListener("popstate", onPop);
  }, []);
  const navigate = (next: string) => {
    history.pushState(null, "", next);
    setRoute({ path: location.pathname, search: location.search });
    applyRouteSideEffects();
  };
  return { ...route, navigate };
}
