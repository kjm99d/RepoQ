import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { I18nProvider } from "../i18n";
import { LoginPage } from "../auth/LoginPage";

const originalFetch = globalThis.fetch;

describe("LoginPage", () => {
  beforeEach(() => {
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...window.location, href: "/login" } as Location,
    });
  });
  afterEach(() => {
    globalThis.fetch = originalFetch;
  });

  it("renders the form fields", () => {
    render(
      <I18nProvider>
        <LoginPage />
      </I18nProvider>,
    );
    const buttons = screen.getAllByRole("button");
    expect(buttons.length).toBeGreaterThan(0);
    expect(document.querySelector("form.login-panel")).not.toBeNull();
    expect(document.querySelector("input[autocomplete='username']")).not.toBeNull();
    expect(document.querySelector("input[autocomplete='current-password']")).not.toBeNull();
  });

  it("submitting fires fetch to /login with credentials", async () => {
    const fetchMock = vi.fn(
      async () =>
        new Response(JSON.stringify({ user: { role: "user" } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ) as unknown as typeof fetch;
    globalThis.fetch = fetchMock;

    render(
      <I18nProvider>
        <LoginPage />
      </I18nProvider>,
    );

    const usernameInput = document.querySelector("input[autocomplete='username']") as HTMLInputElement;
    const passwordInput = document.querySelector("input[autocomplete='current-password']") as HTMLInputElement;
    fireEvent.change(usernameInput, { target: { value: "alice" } });
    fireEvent.change(passwordInput, { target: { value: "pw" } });

    const form = document.querySelector("form.login-panel") as HTMLFormElement;
    fireEvent.submit(form);

    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalled();
    });
    const calls = (fetchMock as unknown as ReturnType<typeof vi.fn>).mock.calls;
    const first = calls[0] ?? [];
    expect(first[0]).toBe("/login");
    const init = (first[1] ?? {}) as RequestInit;
    expect(init.method).toBe("POST");
    expect(init.body).toBe(JSON.stringify({ username: "alice", password: "pw" }));
  });
});
