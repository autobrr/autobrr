/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { StrictMode, useState } from "react";
import { onlineManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { APIClient } from "@api/APIClient";
import { APIKeyAddForm, APIKeyUpdateForm } from "@forms/settings/APIKeyForms";
import APISettings from "@screens/settings/Api";
import { AuthContext } from "@utils/Context";
import "@app/i18n";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  AuthContext.reset();
});

const createdKey: APIKey = { id: 4, name: "sonarr", key: "mock-created-key", scopes: ["filters:read"], created_at: new Date() };

// Headless UI decides outside clicks from the mousedown target, which a bare fireEvent.click never sends.
const press = (element: HTMLElement) => {
  fireEvent.pointerDown(element);
  fireEvent.mouseDown(element);
  fireEvent.pointerUp(element);
  fireEvent.mouseUp(element);
  fireEvent.click(element);
};

// The drawer moves focus into itself after opening, which would close a popover opened before that.
const renderAddForm = async () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={() => {}} />
    </QueryClientProvider>
  );

  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("dialog")));
};

test("new key requires at least one permission", async () => {
  const create = vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  await renderAddForm();

  fireEvent.change(document.querySelector("input#name") as HTMLInputElement, { target: { value: "sonarr" } });
  fireEvent.click(screen.getByText("Create"));

  expect(await screen.findByText("Add at least one permission")).toBeTruthy();
  expect(create).not.toHaveBeenCalled();
});

test("added permissions default to the lowest access level and can be raised", async () => {
  const create = vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  await renderAddForm();

  fireEvent.change(document.querySelector("input#name") as HTMLInputElement, { target: { value: "sonarr" } });

  fireEvent.click(screen.getByText("Add permissions"));
  press(await screen.findByLabelText("Filters"));
  press(screen.getByLabelText("Lists"));

  expect(screen.getByText("Filters and their actions.")).toBeTruthy();

  press(screen.getAllByRole("button", { name: /Read-only/ })[0]);
  press(await screen.findByRole("menuitem", { name: "Read and write" }));

  press(screen.getByRole("button", { name: /Read-only/ }));
  press(await screen.findByRole("menuitem", { name: "Trigger only" }));

  fireEvent.click(screen.getByText("Create"));

  await waitFor(() => expect(create).toHaveBeenCalled());
  expect(create.mock.calls[0][0]).toEqual({ name: "sonarr", scopes: ["filters:write", "lists:invoke"] });
});

test("removing a permission from an existing key keeps the rest", async () => {
  const update = vi.spyOn(APIClient.apikeys, "update").mockResolvedValue(undefined);
  const apikey: APIKey = { id: 3, name: "omegabrr", scopes: ["filters:write", "lists:write"], created_at: new Date() };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyUpdateForm isOpen={true} toggle={() => {}} data={apikey} />
    </QueryClientProvider>
  );

  expect(screen.getByText("Filters and their actions.")).toBeTruthy();

  fireEvent.click(screen.getByTitle("Remove Filters permission"));

  expect(screen.queryByText("Filters and their actions.")).toBeNull();

  fireEvent.click(screen.getByText("Save"));

  await waitFor(() => expect(update).toHaveBeenCalled());
  expect(update.mock.calls[0][0]).toMatchObject({ id: 3, scopes: ["lists:write"] });
});

test("updating a key submits the edited name", async () => {
  const update = vi.spyOn(APIClient.apikeys, "update").mockResolvedValue(undefined);
  const apikey: APIKey = { id: 3, name: "omegabrr", scopes: ["filters:write"], created_at: new Date() };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyUpdateForm isOpen={true} toggle={() => {}} data={apikey} />
    </QueryClientProvider>
  );

  fireEvent.change(document.querySelector("input#name") as HTMLInputElement, { target: { value: "omegabrr-renamed" } });
  fireEvent.click(screen.getByText("Save"));

  await waitFor(() => expect(update).toHaveBeenCalled());
  expect(update.mock.calls[0][0]).toMatchObject({ id: 3, name: "omegabrr-renamed", scopes: ["filters:write"] });
});

test("a created key is shown once until the drawer is closed", async () => {
  const toggle = vi.fn();
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("dialog")));

  fireEvent.change(document.querySelector("input#name") as HTMLInputElement, { target: { value: "sonarr" } });
  fireEvent.click(screen.getByText("Add permissions"));
  press(await screen.findByLabelText("Filters"));
  fireEvent.click(screen.getByText("Create"));

  expect(await screen.findByText("API key created")).toBeTruthy();
  expect((document.querySelector("input#keyfield") as HTMLInputElement).value).toBe("mock-created-key");
  expect(toggle).not.toHaveBeenCalled();

  await doneIsReady();
  fireEvent.click(screen.getByText("Done"));

  expect(toggle).toHaveBeenCalled();
});

// Done is disabled for the first 500ms.
const doneIsReady = () => waitFor(() => expect((screen.getByText("Done") as HTMLButtonElement).disabled).toBe(false));

const backdrop = () => document.querySelector("[role='presentation'].fixed.inset-0") as HTMLElement;

const fillAndCreate = async () => {
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("dialog")));
  fireEvent.change(document.querySelector("input#name") as HTMLInputElement, { target: { value: "sonarr" } });
  fireEvent.click(screen.getByText("Add permissions"));
  press(await screen.findByLabelText("Filters"));
  fireEvent.click(screen.getByText("Create"));
};

test("the form closes on outside click and Escape until a key is created", async () => {
  const toggle = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("dialog")));

  press(backdrop());
  expect(toggle).toHaveBeenCalledTimes(1);

  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  expect(toggle).toHaveBeenCalledTimes(2);
});

test("closing right after the create request starts keeps the drawer open", async () => {
  const toggle = vi.fn();
  // Fires before React has rendered the pending state.
  const create = vi.spyOn(APIClient.apikeys, "create").mockImplementation(() => {
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    fireEvent.click(screen.getByText("Cancel"));
    fireEvent.click(screen.getByRole("button", { name: "Close panel" }));
    return new Promise(() => {});
  });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await waitFor(() => expect(create).toHaveBeenCalled());

  expect(toggle).not.toHaveBeenCalled();
});

test.each([
  ["an outside click", () => press(backdrop())],
  ["Escape", () => fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" })],
  ["Cancel", () => fireEvent.click(screen.getByText("Cancel"))],
  ["the X", () => fireEvent.click(screen.getByRole("button", { name: "Close panel" }))]
])("%s asks before closing the drawer while a key is being created", async (_, dismiss) => {
  const toggle = vi.fn();
  const create = vi.spyOn(APIClient.apikeys, "create").mockReturnValue(new Promise(() => {}));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await waitFor(() => expect(create).toHaveBeenCalled());

  dismiss();
  await screen.findByText("Close without the key?");
  expect(toggle).not.toHaveBeenCalled();

  fireEvent.click(screen.getAllByRole("button", { name: "Close panel" }).at(-1)!);
  expect(toggle).toHaveBeenCalledTimes(1);
});

test("Cancel asks when the key arrives but is not rendered yet", async () => {
  const toggle = vi.fn();
  const request = Promise.withResolvers<APIKey>();
  vi.spyOn(APIClient.apikeys, "create").mockReturnValue(request.promise);
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await waitFor(() => expect((screen.getByText("Create") as HTMLButtonElement).disabled).toBe(true));

  const cancel = screen.getByText("Cancel");
  const settled = new Promise<void>(resolve => {
    client.getMutationCache().subscribe(({ mutation }) => {
      if (mutation?.state.status === "success") {
        cancel.click();
        resolve();
      }
    });
  });
  request.resolve(createdKey);
  await act(() => settled);

  expect(await screen.findByText("Close without the key?")).toBeTruthy();
  expect(toggle).not.toHaveBeenCalled();
  expect(await screen.findByText("API key created")).toBeTruthy();
});

test("the second click of a double-click on Create does not trigger Done", async () => {
  const toggle = vi.fn();
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  const done = await screen.findByText("Done");

  fireEvent.click(done);
  expect(toggle).not.toHaveBeenCalled();

  await doneIsReady();
  fireEvent.click(done);
  expect(toggle).toHaveBeenCalledTimes(1);
});

test("two quick clicks on Create send one request, and a failed one can be retried", async () => {
  const request = Promise.withResolvers<APIKey>();
  const create = vi.spyOn(APIClient.apikeys, "create").mockReturnValueOnce(request.promise).mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={vi.fn()} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect((screen.getByText("Create") as HTMLButtonElement).disabled).toBe(true));
  expect(create).toHaveBeenCalledTimes(1);

  request.reject(new Error("boom"));
  await waitFor(() => expect((screen.getByText("Create") as HTMLButtonElement).disabled).toBe(false));
  fireEvent.click(screen.getByText("Create"));

  expect(await screen.findByText("API key created")).toBeTruthy();
  expect(create).toHaveBeenCalledTimes(2);
});

test("the button that opened the drawer does not close it", async () => {
  AuthContext.set({
    isLoggedIn: true, username: "ze0s", authMethod: "password", authMode: "builtin",
    capabilities: { password_login: true, oidc_login: false, onboarding: true, account_management: true, api_key_management: true, proxy_guards: false }
  });
  vi.spyOn(APIClient.apikeys, "getAll").mockResolvedValue([createdKey]);
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APISettings />
    </QueryClientProvider>
  );
  const addNew = await screen.findByText("Add new");
  fireEvent.click(addNew);
  await screen.findByRole("dialog");
  await fillAndCreate();
  await screen.findByText("API key created");

  fireEvent.click(addNew);
  await doneIsReady();

  expect(document.querySelector("input#keyfield")).toBeTruthy();
  expect(screen.getByRole("dialog").hasAttribute("data-open")).toBe(true);
});

test("the confirmation keeps focus in StrictMode", async () => {
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <StrictMode>
      <QueryClientProvider client={new QueryClient()}>
        <APIKeyAddForm isOpen={true} toggle={vi.fn()} />
      </QueryClientProvider>
    </StrictMode>
  );
  await fillAndCreate();
  await screen.findByText("API key created");

  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  const confirm = (await screen.findByText("Close without the key?")).closest("[role=dialog]") as HTMLElement;
  await act(() => new Promise(resolve => setTimeout(resolve, 50)));

  expect(confirm.contains(document.activeElement)).toBe(true);
});

test("Escape on a shown key is marked as handled", async () => {
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={vi.fn()} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await screen.findByText("API key created");

  // fireEvent returns false once preventDefault was called.
  expect(fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" })).toBe(false);
});

test("a reopened drawer closes without asking", async () => {
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  const Harness = () => {
    const [isOpen, setIsOpen] = useState(true);
    return (
      <>
        <button onClick={() => setIsOpen(true)}>Reopen</button>
        <APIKeyAddForm isOpen={isOpen} toggle={() => setIsOpen(open => !open)} />
      </>
    );
  };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Harness />
    </QueryClientProvider>
  );
  await fillAndCreate();
  const done = await screen.findByText("Done");
  await doneIsReady();
  fireEvent.click(done);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  fireEvent.click(screen.getByText("Reopen"));
  fireEvent.keyDown(await screen.findByRole("dialog"), { key: "Escape" });

  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("creating a key while offline still sends the request", async () => {
  const create = vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  onlineManager.setOnline(false);
  try {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <APIKeyAddForm isOpen={true} toggle={vi.fn()} />
      </QueryClientProvider>
    );
    await fillAndCreate();
    await waitFor(() => expect(create).toHaveBeenCalled());
  } finally {
    onlineManager.setOnline(true);
  }
});

test.each([
  ["an outside click", () => press(backdrop())],
  ["Escape", () => fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" })],
  ["the X", () => fireEvent.click(screen.getByRole("button", { name: "Close panel" }))]
])("%s asks before closing the drawer on a shown key", async (_, dismiss) => {
  const toggle = vi.fn();
  vi.spyOn(APIClient.apikeys, "create").mockResolvedValue(createdKey);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  expect(await screen.findByText("API key created")).toBeTruthy();

  dismiss();
  const confirm = within((await screen.findByText("Close without the key?")).closest("[role=dialog]") as HTMLElement);
  expect(toggle).not.toHaveBeenCalled();

  fireEvent.click(confirm.getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(screen.queryByText("Close without the key?")).toBeNull());
  expect(toggle).not.toHaveBeenCalled();
  expect(document.querySelector("input#keyfield")).toBeTruthy();
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("dialog")));

  dismiss();
  fireEvent.keyDown(await screen.findByText("Close without the key?"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByText("Close without the key?")).toBeNull());
  expect(toggle).not.toHaveBeenCalled();

  dismiss();
  await screen.findByText("Close without the key?");
  fireEvent.click(screen.getAllByRole("button", { name: "Close panel" }).at(-1)!);
  expect(toggle).toHaveBeenCalledTimes(1);
});

test("a failed creation can be dismissed again", async () => {
  const toggle = vi.fn();
  const request = Promise.withResolvers<APIKey>();
  vi.spyOn(APIClient.apikeys, "create").mockReturnValue(request.promise);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await waitFor(() => expect((screen.getByText("Create") as HTMLButtonElement).disabled).toBe(true));
  press(backdrop());
  await screen.findByText("Close without the key?");

  request.reject(new Error("boom"));
  await waitFor(() => expect(screen.queryByText("Close without the key?")).toBeNull());
  expect(toggle).not.toHaveBeenCalled();

  press(backdrop());
  expect(toggle).toHaveBeenCalledTimes(1);
});

test("a creation that fails at once can be dismissed again", async () => {
  const toggle = vi.fn();
  const create = vi.spyOn(APIClient.apikeys, "create").mockRejectedValue(new Error("boom"));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <APIKeyAddForm isOpen={true} toggle={toggle} />
    </QueryClientProvider>
  );
  await fillAndCreate();
  await waitFor(() => expect(create).toHaveBeenCalled());

  await act(() => new Promise(resolve => setTimeout(resolve, 20)));

  press(backdrop());
  expect(toggle).toHaveBeenCalledTimes(1);
});
