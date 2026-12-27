/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createMemoryHistory, createRootRouteWithContext, createRoute, createRouter, RouterProvider } from "@tanstack/react-router";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { APIClient } from "@api/APIClient";
import { Toaster, toast } from "@components/hot-toast";
import { FilterDetails } from "@screens/filters/Details";
import { General } from "@screens/filters/sections/General";
import "@app/i18n";

afterEach(() => {
  cleanup();
  toast.remove();
  vi.restoreAllMocks();
});

function renderGeneral() {
  vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const root = createRootRouteWithContext<{ queryClient: QueryClient }>()();
  const auth = createRoute({ getParentRoute: () => root, id: "auth" });
  const authenticated = createRoute({ getParentRoute: () => auth, id: "authenticated-routes" });
  const filters = createRoute({ getParentRoute: () => authenticated, path: "filters" });
  const details = createRoute({
    getParentRoute: () => filters,
    path: "$filterId",
    params: { parse: ({ filterId }) => ({ filterId: Number(filterId) }) },
    component: FilterDetails
  });
  const general = createRoute({ getParentRoute: () => details, path: "/", component: General });
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([authenticated.addChildren([
      filters.addChildren([details.addChildren([general])])
    ])])]),
    history: createMemoryHistory({ initialEntries: ["/filters/1"] }),
    context: { queryClient }
  });

  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>
  );
}

const save = () => act(async () => {
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
});

test.each(["delay", "priority", "max_downloads"])("%s outside the int32 range blocks saving until corrected", async (field) => {
  const filter = {
    id: 1,
    name: "Test filter",
    enabled: true,
    priority: 0,
    max_downloads_unit: "DAY",
    actions: [] as Action[],
    external: [] as ExternalFilter[],
    indexers: [{ id: 1, name: "Test indexer", enabled: true } as Indexer]
  } as Filter;

  vi.spyOn(APIClient.indexers, "getOptions").mockResolvedValue([]);
  vi.spyOn(APIClient.release.profiles.duplicates, "list").mockResolvedValue([]);
  vi.spyOn(APIClient.filters, "getByID").mockResolvedValue(filter);
  const update = vi.spyOn(APIClient.filters, "update").mockImplementation(async (updated) => updated);

  renderGeneral();
  await screen.findByRole("button", { name: "Save" });
  const input = await waitFor(() => {
    const element = document.getElementById(field);
    expect(element).not.toBeNull();
    return element as HTMLInputElement;
  });

  fireEvent.change(input, { target: { value: "1000000000000" } });
  await save();
  expect(update).not.toHaveBeenCalled();
  expect(screen.getByText("Must be a whole number between -2147483648 and 2147483647")).toBeTruthy();

  fireEvent.change(input, { target: { value: "2147483647" } });
  await save();
  await waitFor(() => expect(update).toHaveBeenCalledWith(expect.objectContaining({ [field]: 2147483647 })));
});
