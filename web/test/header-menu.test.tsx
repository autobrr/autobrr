/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import "@app/i18n";
import { APIClient } from "@api/APIClient";
import { Header } from "@components/header";

vi.mock("@app/logo.svg?react", () => ({ default: () => null }));
vi.mock("@hooks/useInbox", () => ({ useInboxEvents: () => {} }));
vi.mock("@components/header/AlertBanner", () => ({ AlertBanner: () => null }));
vi.mock("@components/header/RightNav", () => ({ RightNav: () => null }));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const renderHeader = async (path: string) => {
  vi.spyOn(APIClient.notifications.inbox, "list").mockResolvedValue({ data: [], count: 0, unread_count: 0 } as never);
  const rootRoute = createRootRoute({ component: Header });
  const routes = ["/", "/notifications"].map((path) => createRoute({ getParentRoute: () => rootRoute, path }));
  const router = createRouter({ routeTree: rootRoute.addChildren(routes), history: createMemoryHistory({ initialEntries: [path] }) });

  await act(async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    );
  });
};

const menuButton = () => screen.getByRole("button", { name: /open main menu/i });

test("the logo closes the mobile menu on the dashboard", async () => {
  await renderHeader("/");
  fireEvent.click(menuButton());
  expect(menuButton().getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(screen.getByRole("link", { name: "autobrr" }));

  await waitFor(() => expect(menuButton().getAttribute("aria-expanded")).toBe("false"));
});

test("view all closes the mobile menu and the inbox on the notifications page", async () => {
  await renderHeader("/notifications");
  fireEvent.click(menuButton());
  fireEvent.click(screen.getByRole("button", { name: /^notifications/i }));

  fireEvent.click(await screen.findByRole("link", { name: /view all/i }));

  await waitFor(() => expect(menuButton().getAttribute("aria-expanded")).toBe("false"));
  expect(screen.queryByRole("link", { name: /view all/i })).toBeNull();
});
