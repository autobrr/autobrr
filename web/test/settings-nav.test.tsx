/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { createMemoryHistory, createRootRoute, createRoute, createRouter, Outlet, RouterProvider } from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import "@app/i18n";
import { Settings } from "@screens/Settings";

afterEach(cleanup);

const renderSettings = async (path: string) => {
  const rootRoute = createRootRoute({ component: () => <><a href="#logo">Logo</a><Outlet /></> });
  const settingsRoute = createRoute({ getParentRoute: () => rootRoute, path: "settings", component: Settings });
  const children = ["/", "irc", "feeds"].map((path) => createRoute({ getParentRoute: () => settingsRoute, path }));
  const slowRoute = createRoute({ getParentRoute: () => settingsRoute, path: "lists", loader: () => new Promise<void>(() => {}) });
  const slowPage = createRoute({ getParentRoute: () => rootRoute, path: "filters", loader: () => new Promise<void>(() => {}) });
  const page = createRoute({ getParentRoute: () => rootRoute, path: "logs" });
  const router = createRouter({
    routeTree: rootRoute.addChildren([page, slowPage, settingsRoute.addChildren([...children, slowRoute])]),
    history: createMemoryHistory({ initialEntries: [path] })
  });

  await act(async () => {
    render(<RouterProvider router={router} />);
  });

  return router;
};

const menuButton = () => screen.getByRole("button");

test.each([
  ["/settings", "Settings: Application"],
  ["/settings/irc", "Settings: IRC"],
  ["/settings/IRC", "Settings: IRC"]
])("the menu button on %s names the current section", async (path, name) => {
  await renderSettings(path);

  expect(menuButton().textContent).toBe(name);
  expect(menuButton().getAttribute("aria-expanded")).toBe("false");
});

test("choosing a section closes the menu and updates the button", async () => {
  await renderSettings("/settings/irc");
  fireEvent.click(menuButton());
  expect(menuButton().getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(screen.getByRole("link", { name: "Feeds" }));

  await waitFor(() => expect(menuButton().textContent).toBe("Settings: Feeds"));
  expect(menuButton().getAttribute("aria-expanded")).toBe("false");
});

test("choosing the current section closes the menu", async () => {
  await renderSettings("/settings/irc");
  fireEvent.click(menuButton());

  fireEvent.click(screen.getByRole("link", { name: "IRC" }));

  await waitFor(() => expect(menuButton().getAttribute("aria-expanded")).toBe("false"));
});

test("the button names the chosen section while it is still loading", async () => {
  await renderSettings("/settings/irc");
  fireEvent.click(menuButton());

  fireEvent.click(screen.getByRole("link", { name: "Lists" }));

  await waitFor(() => expect(menuButton().textContent).toBe("Settings: Lists"));
});

test("the button keeps the section while a page outside settings is loading", async () => {
  const router = await renderSettings("/settings/irc");

  await act(async () => {
    void router.navigate({ to: "/filters" });
  });

  expect(router.state.location.pathname).toBe("/filters");
  expect(menuButton().textContent).toBe("Settings: IRC");
});

test("going back closes the menu", async () => {
  const router = await renderSettings("/settings/feeds");
  await act(() => router.navigate({ to: "/settings/irc" }));
  fireEvent.click(menuButton());
  expect(menuButton().getAttribute("aria-expanded")).toBe("true");

  act(() => router.history.back());

  await waitFor(() => expect(menuButton().textContent).toBe("Settings: Feeds"));
  expect(menuButton().getAttribute("aria-expanded")).toBe("false");
});

test.each([
  ["closed", "/settings/feeds"],
  ["closed", "/filters"],
  ["closed", "/logs"],
  ["open", "/logs"],
  ["open", "/filters"]
])("with the menu %s, navigating to %s from elsewhere keeps the focus", async (menu, to) => {
  const router = await renderSettings("/settings/irc");
  if (menu === "open") {
    fireEvent.click(menuButton());
  }
  const logo = screen.getByRole("link", { name: "Logo" });
  logo.focus();

  await act(async () => {
    void router.navigate({ to });
  });

  expect(router.state.location.pathname).toBe(to);
  expect(document.activeElement).toBe(logo);
});

test("going back from a section that is still loading closes the menu", async () => {
  const router = await renderSettings("/settings/irc");
  await act(async () => {
    void router.navigate({ to: "/settings/lists" });
  });
  fireEvent.click(menuButton());
  expect(menuButton().getAttribute("aria-expanded")).toBe("true");

  act(() => router.history.back());

  await waitFor(() => expect(menuButton().textContent).toBe("Settings: IRC"));
  expect(menuButton().getAttribute("aria-expanded")).toBe("false");
});

test("leaving settings while a section is still loading keeps the focus", async () => {
  const router = await renderSettings("/settings/irc");
  await act(async () => {
    void router.navigate({ to: "/settings/lists" });
  });
  fireEvent.click(menuButton());
  const logo = screen.getByRole("link", { name: "Logo" });
  logo.focus();

  await act(async () => {
    void router.navigate({ to: "/filters" });
  });

  expect(menuButton().textContent).toBe("Settings: IRC");
  expect(document.activeElement).toBe(logo);
});

test("the closed menu hides the links on small screens only", async () => {
  await renderSettings("/settings/irc");
  const nav = screen.getByRole("navigation");

  expect(menuButton().classList).toContain("lg:hidden");
  expect(screen.getByRole("link", { name: "Feeds" })).toBeTruthy();
  expect(nav.classList).toContain("hidden");
  expect(nav.classList).toContain("lg:block");

  fireEvent.click(menuButton());
  expect(nav.classList).not.toContain("hidden");
});
