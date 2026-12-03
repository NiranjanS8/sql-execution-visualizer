import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { EditorPreferencesProvider } from "../../app/providers/EditorPreferencesProvider";
import { ThemeProvider } from "../../app/providers/ThemeProvider";
import { SettingsDialog } from "./SettingsDialog";

const healthBody = {
  status: "ok",
  service: "querylens",
  version: "0.1.0-dev",
  time: "2026-12-03T10:00:00Z",
  uptimeMs: 1_000,
};

function renderSettings() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });

  return render(
    <ThemeProvider>
      <EditorPreferencesProvider>
        <QueryClientProvider client={client}>
          <SettingsDialog open onClose={() => undefined} />
        </QueryClientProvider>
      </EditorPreferencesProvider>
    </ThemeProvider>,
  );
}

describe("SettingsDialog", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.dataset.theme = "dark";
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(healthBody), { status: 200 })),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("shows appearance, editor, limits, shortcuts, and about", async () => {
    renderSettings();

    expect(screen.getByRole("radiogroup", { name: "Theme" })).toBeInTheDocument();
    expect(screen.getByLabelText("Font size")).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: /wrap long lines/i })).toBeInTheDocument();
    expect(screen.getByText("Result rows")).toBeInTheDocument();
    expect(screen.getByText("Ctrl/Cmd + Enter")).toBeInTheDocument();
    expect(await screen.findByText("v0.1.0-dev")).toBeInTheDocument();
  });

  it("switches the theme from the appearance controls", () => {
    renderSettings();

    fireEvent.click(screen.getByRole("radio", { name: "Light" }));

    expect(screen.getByRole("radio", { name: "Light" })).toHaveAttribute("aria-checked", "true");
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("moves between theme radios with arrow keys", () => {
    renderSettings();

    const group = screen.getByRole("radiogroup", { name: "Theme" });
    fireEvent.keyDown(group, { key: "ArrowRight" });

    expect(screen.getByRole("radio", { name: "Light" })).toHaveAttribute("aria-checked", "true");
    expect(document.activeElement).toBe(screen.getByRole("radio", { name: "Light" }));

    fireEvent.keyDown(group, { key: "End" });
    expect(screen.getByRole("radio", { name: "System" })).toHaveAttribute("aria-checked", "true");
  });

  it("stores editor preferences for the browser", async () => {
    renderSettings();

    fireEvent.change(screen.getByLabelText("Font size"), { target: { value: "14" } });
    fireEvent.click(screen.getByRole("checkbox", { name: /wrap long lines/i }));

    await waitFor(() => {
      expect(JSON.parse(window.localStorage.getItem("querylens.editor") ?? "{}")).toEqual({
        fontSize: 14,
        wrap: false,
      });
    });
  });

  it("resets preferences to their defaults", () => {
    renderSettings();

    fireEvent.click(screen.getByRole("radio", { name: "Light" }));
    fireEvent.change(screen.getByLabelText("Font size"), { target: { value: "15" } });
    fireEvent.click(screen.getByRole("checkbox", { name: /wrap long lines/i }));

    fireEvent.click(screen.getByRole("button", { name: "Reset preferences" }));

    expect(screen.getByLabelText("Font size")).toHaveValue("12");
    expect(screen.getByRole("checkbox", { name: /wrap long lines/i })).toBeChecked();
    expect(screen.getByRole("radio", { name: "System" })).toHaveAttribute("aria-checked", "true");
    expect(document.documentElement.dataset.theme).toBe("dark");
  });
});
