import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "../api";

const originalFetch = globalThis.fetch;

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  return new Response(JSON.stringify(body), {
    status: init.status ?? 200,
    headers: { "Content-Type": "application/json", ...(init.headers ?? {}) },
  });
}

describe("api", () => {
  beforeEach(() => {
    document.cookie = "qa_csrf=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/";
  });
  afterEach(() => {
    globalThis.fetch = originalFetch;
    document.cookie = "qa_csrf=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/";
  });

  it("aborts and surfaces ApiError when withTimeout fires", async () => {
    globalThis.fetch = vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
      return new Promise<Response>((_resolve, reject) => {
        const signal = init?.signal;
        if (signal) {
          signal.addEventListener("abort", () => {
            reject(new DOMException("Timeout", "TimeoutError"));
          });
        }
      });
    }) as unknown as typeof fetch;

    await expect(api("/x", { timeoutMs: 5 })).rejects.toBeInstanceOf(ApiError);
  });

  it("ApiError carries the HTTP status", async () => {
    globalThis.fetch = vi.fn(async () => jsonResponse({ error: "nope" }, { status: 418 })) as unknown as typeof fetch;
    try {
      await api("/x");
      throw new Error("should have thrown");
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError);
      expect((err as ApiError).status).toBe(418);
      expect((err as ApiError).message).toBe("nope");
    }
  });

  it("injects X-CSRF-Token header on POST when qa_csrf cookie is set", async () => {
    document.cookie = "qa_csrf=secret-token; path=/";
    const fetchMock = vi.fn(async () => jsonResponse({ ok: true })) as unknown as typeof fetch;
    globalThis.fetch = fetchMock;

    await api("/x", { method: "POST", body: JSON.stringify({ a: 1 }) });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const calls = (fetchMock as unknown as ReturnType<typeof vi.fn>).mock.calls;
    const init = (calls[0]?.[1] ?? {}) as RequestInit;
    const headers = (init.headers ?? {}) as Record<string, string>;
    expect(headers["X-CSRF-Token"]).toBe("secret-token");
  });
});
