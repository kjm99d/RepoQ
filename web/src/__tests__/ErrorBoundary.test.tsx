/// <reference types="@testing-library/jest-dom" />
import { describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { useState } from "react";
import { ErrorBoundary } from "../components/ErrorBoundary";

function Boom({ shouldThrow }: { shouldThrow: boolean }) {
  if (shouldThrow) throw new Error("boom!");
  return <div>ok</div>;
}

describe("ErrorBoundary", () => {
  it("renders fallback when child throws", () => {
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      <ErrorBoundary fallback={<div>fallback content</div>}>
        <Boom shouldThrow />
      </ErrorBoundary>,
    );
    expect(screen.getByText("fallback content")).toBeInTheDocument();
    errSpy.mockRestore();
  });

  it("reset() clears the error and re-renders children", () => {
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    function Wrapper() {
      const [throwIt, setThrowIt] = useState(true);
      return (
        <ErrorBoundary
          fallback={(_err, reset) => (
            <button
              type="button"
              onClick={() => {
                setThrowIt(false);
                reset();
              }}
            >
              retry
            </button>
          )}
        >
          <Boom shouldThrow={throwIt} />
        </ErrorBoundary>
      );
    }

    render(<Wrapper />);
    fireEvent.click(screen.getByRole("button", { name: "retry" }));
    expect(screen.getByText("ok")).toBeInTheDocument();
    errSpy.mockRestore();
  });
});
