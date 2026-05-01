import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";

type AlertOptions = { message: string; title?: string; okLabel?: string };
type ConfirmOptions = { message: string; title?: string; okLabel?: string; cancelLabel?: string };
type PromptOptions = { message: string; title?: string; defaultValue?: string; okLabel?: string; cancelLabel?: string };

type DialogContextValue = {
  alert: (opts: AlertOptions | string) => Promise<void>;
  confirm: (opts: ConfirmOptions | string) => Promise<boolean>;
  prompt: (opts: PromptOptions | string) => Promise<string | null>;
};

const DialogContext = createContext<DialogContextValue | null>(null);

type AlertState = { kind: "alert"; opts: AlertOptions; resolve: () => void };
type ConfirmState = { kind: "confirm"; opts: ConfirmOptions; resolve: (ok: boolean) => void };
type PromptState = { kind: "prompt"; opts: PromptOptions; value: string; resolve: (val: string | null) => void };
type DialogState = AlertState | ConfirmState | PromptState | null;

export function DialogProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<DialogState>(null);

  const alert = useCallback((opts: AlertOptions | string) => {
    const next = typeof opts === "string" ? { message: opts } : opts;
    return new Promise<void>(resolve => {
      setState({ kind: "alert", opts: next, resolve });
    });
  }, []);

  const confirm = useCallback((opts: ConfirmOptions | string) => {
    const next = typeof opts === "string" ? { message: opts } : opts;
    return new Promise<boolean>(resolve => {
      setState({ kind: "confirm", opts: next, resolve });
    });
  }, []);

  const prompt = useCallback((opts: PromptOptions | string) => {
    const next = typeof opts === "string" ? { message: opts } : opts;
    return new Promise<string | null>(resolve => {
      setState({ kind: "prompt", opts: next, value: next.defaultValue ?? "", resolve });
    });
  }, []);

  function close() {
    setState(null);
  }

  return (
    <DialogContext.Provider value={{ alert, confirm, prompt }}>
      {children}
      {state?.kind === "alert" && (
        <ModalShell title={state.opts.title} onClose={() => { state.resolve(); close(); }}>
          <p className="modal-message">{state.opts.message}</p>
          <div className="modal-actions">
            <button type="button" autoFocus onClick={() => { state.resolve(); close(); }}>{state.opts.okLabel ?? "확인"}</button>
          </div>
        </ModalShell>
      )}
      {state?.kind === "confirm" && (
        <ModalShell title={state.opts.title} onClose={() => { state.resolve(false); close(); }}>
          <p className="modal-message">{state.opts.message}</p>
          <div className="modal-actions">
            <button type="button" className="secondary" onClick={() => { state.resolve(false); close(); }}>{state.opts.cancelLabel ?? "취소"}</button>
            <button type="button" autoFocus onClick={() => { state.resolve(true); close(); }}>{state.opts.okLabel ?? "확인"}</button>
          </div>
        </ModalShell>
      )}
      {state?.kind === "prompt" && (
        <ModalShell title={state.opts.title} onClose={() => { state.resolve(null); close(); }}>
          <p className="modal-message">{state.opts.message}</p>
          <input
            autoFocus
            className="modal-input"
            value={state.value}
            onChange={e => setState(prev => prev && prev.kind === "prompt" ? { ...prev, value: e.target.value } : prev)}
            onKeyDown={e => {
              if (e.key === "Enter") { e.preventDefault(); state.resolve(state.value); close(); }
              if (e.key === "Escape") { e.preventDefault(); state.resolve(null); close(); }
            }}
          />
          <div className="modal-actions">
            <button type="button" className="secondary" onClick={() => { state.resolve(null); close(); }}>{state.opts.cancelLabel ?? "취소"}</button>
            <button type="button" onClick={() => { state.resolve(state.value); close(); }}>{state.opts.okLabel ?? "확인"}</button>
          </div>
        </ModalShell>
      )}
    </DialogContext.Provider>
  );
}

export function useDialog(): DialogContextValue {
  const ctx = useContext(DialogContext);
  if (!ctx) throw new Error("useDialog must be used within <DialogProvider>");
  return ctx;
}

function ModalShell({ title, onClose, children }: { title?: string; onClose: () => void; children: ReactNode }) {
  const panelRef = useRef<HTMLElement | null>(null);
  useModalA11y(panelRef, onClose);
  return (
    <div className="modal-backdrop" role="presentation" onMouseDown={onClose}>
      <section ref={panelRef} className="modal-panel modal-dialog" role="dialog" aria-modal="true" aria-label={title ?? "Dialog"} onMouseDown={e => e.stopPropagation()}>
        {title && <header className="modal-title"><h3>{title}</h3></header>}
        {children}
      </section>
    </div>
  );
}

const FOCUSABLE_SELECTOR = 'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function useModalA11y(panelRef: React.RefObject<HTMLElement | null>, onClose: () => void) {
  useEffect(() => {
    const previouslyFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const panel = panelRef.current;
    if (panel) {
      const focusables = panel.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR);
      const first = focusables[0];
      if (first) first.focus();
      else panel.focus();
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
        return;
      }
      if (e.key !== "Tab") return;
      const current = panelRef.current;
      if (!current) return;
      const focusables = Array.from(current.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(el => !el.hasAttribute("disabled"));
      if (focusables.length === 0) {
        e.preventDefault();
        return;
      }
      const first = focusables[0]!;
      const last = focusables[focusables.length - 1]!;
      const active = document.activeElement as HTMLElement | null;
      if (e.shiftKey) {
        if (active === first || !current.contains(active)) {
          e.preventDefault();
          last.focus();
        }
      } else if (active === last) {
        e.preventDefault();
        first.focus();
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      if (previouslyFocused && document.contains(previouslyFocused)) {
        previouslyFocused.focus();
      }
    };
  }, [panelRef, onClose]);
}
