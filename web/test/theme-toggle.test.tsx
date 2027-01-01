/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import "@app/i18n";
import { ThemeToggle } from "@components/header/ThemeToggle";
import { SettingsContext } from "@utils/Context";

afterEach(() => {
  cleanup();
  SettingsContext.reset();
});

test("the theme toggle cycles through light, dark and system", async () => {
  SettingsContext.set((prev) => ({ ...prev, theme: "light" }));
  render(<ThemeToggle />);

  fireEvent.click(await screen.findByRole("button", { name: "Light mode (click for dark)" }));
  expect(SettingsContext.get().theme).toBe("dark");

  fireEvent.click(await screen.findByRole("button", { name: "Dark mode (click for system)" }));
  expect(SettingsContext.get().theme).toBe("system");

  fireEvent.click(await screen.findByRole("button", { name: "System mode (click for light)" }));
  expect(SettingsContext.get().theme).toBe("light");
});
