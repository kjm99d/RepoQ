export class ApiError extends Error {
  status: number;
  bodyText?: string;
  constructor(message: string, status: number, bodyText?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.bodyText = bodyText;
  }
}

const MUTATING_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const DEFAULT_TIMEOUT_MS = 15000;

let onUnauthorizedCallback: (() => void) | null = null;

export function setOnUnauthorized(cb: (() => void) | null): void {
  onUnauthorizedCallback = cb;
}

function readCookie(name: string): string | null {
  const cookies = document.cookie ? document.cookie.split("; ") : [];
  for (const entry of cookies) {
    const eq = entry.indexOf("=");
    if (eq < 0) continue;
    if (entry.slice(0, eq) === name) {
      const raw = entry.slice(eq + 1);
      try {
        return decodeURIComponent(raw);
      } catch {
        return raw;
      }
    }
  }
  return null;
}

function withTimeout(ms: number, signal?: AbortSignal): { signal: AbortSignal; cancel: () => void } {
  const ctrl = new AbortController();
  const timer = window.setTimeout(() => {
    ctrl.abort(new DOMException("Timeout", "TimeoutError"));
  }, ms);
  let externalListener: (() => void) | null = null;
  if (signal) {
    if (signal.aborted) {
      ctrl.abort(signal.reason);
    } else {
      externalListener = () => ctrl.abort(signal.reason);
      signal.addEventListener("abort", externalListener);
    }
  }
  const cancel = () => {
    window.clearTimeout(timer);
    if (signal && externalListener) {
      signal.removeEventListener("abort", externalListener);
    }
  };
  return { signal: ctrl.signal, cancel };
}

async function safeParseJson(res: Response): Promise<unknown> {
  const ct = res.headers.get("Content-Type") ?? "";
  if (!ct.toLowerCase().includes("application/json")) {
    return {};
  }
  const text = await res.text();
  if (!text) return {};
  try {
    return JSON.parse(text);
  } catch {
    throw new ApiError(`Invalid JSON response`, res.status, text);
  }
}

export type ApiOptions = RequestInit & {
  signal?: AbortSignal;
  timeoutMs?: number;
};

type RetryOptions = { attempts: number; baseMs: number };

function isRetryableError(err: unknown): boolean {
  if (err instanceof DOMException && (err.name === "AbortError" || err.name === "TimeoutError")) {
    return false;
  }
  if (err instanceof ApiError) {
    if (err.status === 0) return false;
    return err.status >= 500 && err.status < 600;
  }
  if (err instanceof TypeError) return true;
  return false;
}

async function withRetry<T>(fn: () => Promise<T>, opts: RetryOptions, signal?: AbortSignal): Promise<T> {
  let lastErr: unknown;
  for (let attempt = 0; attempt < Math.max(1, opts.attempts); attempt++) {
    if (signal?.aborted) throw new ApiError("Request aborted", 0);
    try {
      return await fn();
    } catch (err) {
      lastErr = err;
      if (signal?.aborted) throw err;
      if (attempt >= opts.attempts - 1) break;
      if (!isRetryableError(err)) break;
      const delay = opts.baseMs * (attempt + 1);
      await new Promise<void>(resolve => {
        const timer = window.setTimeout(resolve, delay);
        signal?.addEventListener("abort", () => {
          window.clearTimeout(timer);
          resolve();
        }, { once: true });
      });
    }
  }
  throw lastErr;
}

export async function api<T>(path: string, init?: ApiOptions): Promise<T> {
  const method = (init?.method ?? "GET").toUpperCase();
  const timeoutMs = init?.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  const { signal, cancel } = withTimeout(timeoutMs, init?.signal);

  const isFormLike = init?.body instanceof FormData || init?.body instanceof Blob;
  const headers: Record<string, string> = {
    ...(init?.body && !isFormLike ? { "Content-Type": "application/json" } : {}),
    ...((init?.headers as Record<string, string> | undefined) ?? {})
  };

  if (MUTATING_METHODS.has(method)) {
    const csrf = readCookie("qa_csrf");
    if (csrf && !headers["X-CSRF-Token"]) {
      headers["X-CSRF-Token"] = csrf;
    }
  }

  let res: Response;
  try {
    res = await fetch(path, {
      credentials: "same-origin",
      ...init,
      headers,
      signal
    });
  } catch (err) {
    cancel();
    if (err instanceof DOMException && err.name === "AbortError") {
      throw new ApiError("Request aborted", 0);
    }
    if (err instanceof DOMException && err.name === "TimeoutError") {
      throw new ApiError("Request timed out", 0);
    }
    throw err;
  }
  cancel();

  let data: unknown;
  try {
    data = await safeParseJson(res);
  } catch (err) {
    if (err instanceof ApiError) throw err;
    throw new ApiError(`HTTP ${res.status}`, res.status);
  }

  if (!res.ok) {
    if (res.status === 401 && onUnauthorizedCallback) {
      onUnauthorizedCallback();
    }
    const message = (data && typeof data === "object" && "error" in data && typeof (data as Record<string, unknown>).error === "string")
      ? ((data as { error: string }).error)
      : `HTTP ${res.status}`;
    throw new ApiError(message, res.status);
  }
  return data as T;
}

export async function apiArray<T>(path: string, init?: ApiOptions): Promise<T[]> {
  const data = await api<unknown>(path, init);
  if (!Array.isArray(data)) {
    if (import.meta.env.DEV) {
      console.warn(`apiArray: expected array from ${path}, got ${typeof data}`);
    }
    return [];
  }
  return data as T[];
}

export async function apiGet<T>(path: string, init?: ApiOptions): Promise<T> {
  return withRetry(() => api<T>(path, init), { attempts: 2, baseMs: 200 }, init?.signal);
}

export async function apiGetArray<T>(path: string, init?: ApiOptions): Promise<T[]> {
  return withRetry(() => apiArray<T>(path, init), { attempts: 2, baseMs: 200 }, init?.signal);
}

export type AskPayload = {
  question: string;
  session_id: string;
  language: string;
  project_id: number;
  branch_name: string;
};

export async function streamAsk<TEvent>(
  payload: AskPayload,
  onEvent: (event: TEvent) => void,
  options?: { signal?: AbortSignal }
): Promise<void> {
  const csrf = readCookie("qa_csrf");
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (csrf) headers["X-CSRF-Token"] = csrf;

  const res = await fetch("/ask", {
    method: "POST",
    credentials: "same-origin",
    headers,
    body: JSON.stringify(payload),
    signal: options?.signal
  });
  if (!res.ok || !res.body) {
    if (res.status === 401 && onUnauthorizedCallback) {
      onUnauthorizedCallback();
    }
    throw new ApiError(`HTTP ${res.status}`, res.status);
  }

  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  const onAbort = () => {
    reader.cancel().catch(() => {});
  };
  if (options?.signal) {
    if (options.signal.aborted) {
      await reader.cancel().catch(() => {});
      throw new ApiError("Request aborted", 0);
    }
    options.signal.addEventListener("abort", onAbort, { once: true });
  }
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = lines.pop() ?? "";
      for (const line of lines) {
        if (!line.startsWith("data: ")) continue;
        try {
          onEvent(JSON.parse(line.slice(6)) as TEvent);
        } catch {
          continue;
        }
      }
    }
  } finally {
    if (options?.signal) {
      options.signal.removeEventListener("abort", onAbort);
    }
    try {
      reader.releaseLock();
    } catch {
      // already released
    }
  }
}
