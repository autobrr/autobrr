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

async function renderField(field: string, overrides: Partial<Filter> = {}) {
  const filter = {
    id: 1,
    name: "Test filter",
    enabled: true,
    priority: 0,
    max_downloads_unit: "DAY",
    actions: [] as Action[],
    external: [] as ExternalFilter[],
    indexers: [{ id: 1, name: "Test indexer", enabled: true } as Indexer],
    ...overrides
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

  return { update, input };
}

test.each([
  { field: "delay", value: "1000000000000", min: 0 },
  { field: "delay", value: "-1", min: 0 },
  { field: "max_downloads", value: "1000000000000", min: 0 },
  { field: "max_downloads", value: "-1", min: 0 },
  { field: "priority", value: "1000000000000", min: -2147483648 }
])("$field set to $value blocks saving until corrected", async ({ field, value, min }) => {
  const { update, input } = await renderField(field);

  fireEvent.change(input, { target: { value } });
  await save();
  expect(update).not.toHaveBeenCalled();
  expect(screen.getByText(`Must be a whole number between ${min} and 2147483647`)).toBeTruthy();

  fireEvent.change(input, { target: { value: "2147483647" } });
  await save();
  await waitFor(() => expect(update).toHaveBeenCalledWith(expect.objectContaining({ [field]: 2147483647 })));
});

test("priority accepts negative values", async () => {
  const { update, input } = await renderField("priority");

  fireEvent.change(input, { target: { value: "-1" } });
  await save();
  await waitFor(() => expect(update).toHaveBeenCalledWith(expect.objectContaining({ priority: -1 })));
});

test("a rolling period above 10 years blocks saving until corrected", async () => {
  const { update, input } = await renderField("max_downloads_period", {
    max_downloads_unit: "MONTH",
    max_downloads_window_type: "ROLLING"
  });

  fireEvent.change(input, { target: { value: "121" } });
  await save();
  expect(update).not.toHaveBeenCalled();
  expect(screen.getByText("Must be a whole number between 1 and 120")).toBeTruthy();

  fireEvent.change(input, { target: { value: "120" } });
  await save();
  await waitFor(() => expect(update).toHaveBeenCalledWith(expect.objectContaining({ max_downloads_period: 120 })));
});

test("an unused fixed window period does not block saving", async () => {
  const { update, input } = await renderField("max_downloads", {
    max_downloads_window_type: "FIXED",
    max_downloads_period: 2147483647
  });

  fireEvent.change(input, { target: { value: "5" } });
  await save();
  await waitFor(() => expect(update).toHaveBeenCalledWith(expect.objectContaining({ max_downloads: 5 })));
});
