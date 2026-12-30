/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { APIClient } from "@api/APIClient";
import { NotificationAddForm, NotificationUpdateForm } from "@forms/settings/NotificationForms";
import "@app/i18n";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const webhook: ServiceNotification = {
  id: 7,
  name: "Hook",
  enabled: true,
  type: "WEBHOOK",
  events: ["PUSH_APPROVED"],
  webhook: "http://localhost:9999/hook",
  method: "POST",
  headers: "Authorization=Bearer placeholder"
};

test("saving an unrelated change keeps the webhook method and custom headers", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={webhook} />
    </QueryClientProvider>
  );

  expect((screen.getByLabelText("Custom Headers") as HTMLInputElement).value).toBe("Authorization=Bearer placeholder");

  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Renamed" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({
    id: 7,
    name: "Renamed",
    method: "POST",
    headers: "Authorization=Bearer placeholder"
  });
});

test("changing the type keeps the name, enabled flag and selected events", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={webhook} />
    </QueryClientProvider>
  );

  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Renamed" } });

  const picker = document.querySelector("input[id^='react-select'][id$='-input']") as HTMLInputElement;
  fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
  await act(async () => {
    fireEvent.click(await screen.findByText("Discord"));
  });

  expect((screen.getByLabelText(/^Name/) as HTMLInputElement).value).toBe("Renamed");

  fireEvent.change(document.querySelector("input[name='webhook']") as HTMLInputElement, { target: { value: "https://discord.com/api/webhooks/1/new" } });

  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({
    id: 7,
    type: "DISCORD",
    webhook: "https://discord.com/api/webhooks/1/new",
    name: "Renamed",
    enabled: true,
    events: ["PUSH_APPROVED"]
  });
});

const notifiarr: ServiceNotification = {
  id: 8,
  name: "Notifiarr",
  enabled: true,
  type: "NOTIFIARR",
  events: ["PUSH_APPROVED"],
  api_key: "<redacted>"
};

test("a stored notifiarr api key saves without being re-entered", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={notifiarr} />
    </QueryClientProvider>
  );

  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({ api_key: "<redacted>" });
});

test.each([
  ["", "Required"],
  ["not-a-uuid", "Must be a 36 character API key of a-z, 0-9 and dashes"]
])("notifiarr api key %j blocks saving", async (apiKey, message) => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={notifiarr} />
    </QueryClientProvider>
  );

  fireEvent.change(screen.getByLabelText(/^API Key/), { target: { value: apiKey } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).not.toHaveBeenCalled();
  expect(await screen.findByText(message)).toBeTruthy();
});

const bark: ServiceNotification = {
  id: 9,
  name: "Bark",
  enabled: true,
  type: "BARK",
  events: ["PUSH_APPROVED"],
  host: "https://api.day.app",
  token: "<redacted>",
  sound: "minuet",
  topic: "autobrr",
  priority: 1
};

test("a stored bark notification saves its device key, sound, group and level", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={bark} />
    </QueryClientProvider>
  );

  expect((screen.getByLabelText("Sound") as HTMLInputElement).value).toBe("minuet");
  expect((screen.getByLabelText("Group") as HTMLInputElement).value).toBe("autobrr");
  expect(screen.getByText("Time Sensitive")).toBeTruthy();

  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({
    type: "BARK",
    host: "https://api.day.app",
    token: "<redacted>",
    sound: "minuet",
    topic: "autobrr",
    priority: 1
  });
});

test("picking a bark interruption level saves it as priority", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={bark} />
    </QueryClientProvider>
  );

  const picker = document.querySelector("#priority input") as HTMLInputElement;
  fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
  await act(async () => {
    fireEvent.click(await screen.findByText("Critical"));
  });

  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({ type: "BARK", priority: 2 });
});

const invalidBarkUrl = "Must be an http:// or https:// URL without query parameters";

test.each([
  ["", "Required"],
  ["api.day.app", invalidBarkUrl],
  ["http://:8080", invalidBarkUrl],
  ["https://?x", invalidBarkUrl],
  ["https://api.day.app?device_key=other", invalidBarkUrl]
])("bark server url %j blocks saving", async (host, message) => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={bark} />
    </QueryClientProvider>
  );

  fireEvent.change(screen.getByLabelText(/^Server URL/), { target: { value: host } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).not.toHaveBeenCalled();
  expect(await screen.findByText(message)).toBeTruthy();
});

const wxPusher: ServiceNotification = {
  id: 12,
  name: "Phone",
  enabled: true,
  type: "WXPUSHER",
  events: ["FEED_REFRESH_ERROR"],
  token: "<redacted>"
};

test.each(["<redacted>", "SPT_example"])("saving WxPusher with token %s preserves the selected events", async (token) => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={wxPusher} />
    </QueryClientProvider>
  );

  const input = screen.getByLabelText(/^Simple Push token/) as HTMLInputElement;
  expect(input.type).toBe("password");
  if (token !== "<redacted>")
    fireEvent.change(input, { target: { value: token } });

  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  expect(update.mock.calls[0][0]).toMatchObject({ type: "WXPUSHER", token, events: wxPusher.events });
});

test("a new WxPusher notification rejects an invalid token and accepts a valid token", async () => {
  const create = vi.spyOn(APIClient.notifications, "create").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationAddForm isOpen={true} toggle={() => {}} />
    </QueryClientProvider>
  );

  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Phone" } });
  const picker = document.querySelector("input[id^='react-select'][id$='-input']") as HTMLInputElement;
  fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
  await act(async () => {
    fireEvent.click(await screen.findByText("WxPusher"));
  });

  const input = screen.getByLabelText(/^Simple Push token/);
  fireEvent.change(input, { target: { value: "AT_example" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });
  expect(create).not.toHaveBeenCalled();
  expect(screen.getByText("Enter one personal token starting with SPT_.")).toBeTruthy();

  fireEvent.change(input, { target: { value: "SPT_example" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });
  expect(create).toHaveBeenCalledTimes(1);
  expect(create.mock.calls[0][0]).toMatchObject({ type: "WXPUSHER", token: "SPT_example" });
});

test("switching to WxPusher clears the saved token and rejects multiple tokens", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={bark} />
    </QueryClientProvider>
  );

  const picker = document.querySelector("input[id^='react-select'][id$='-input']") as HTMLInputElement;
  fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
  await act(async () => {
    fireEvent.click(await screen.findByText("WxPusher"));
  });

  const input = screen.getByLabelText(/^Simple Push token/) as HTMLInputElement;
  expect(input.value).toBe("");
  fireEvent.change(input, { target: { value: "SPT_one,SPT_two" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });
  expect(update).not.toHaveBeenCalled();
  expect(screen.getByText("Enter one personal token starting with SPT_.")).toBeTruthy();
});

test.each([["Bark"], ["Discord", "Bark"]])("a saved WxPusher token stays out of Bark when switching via %s", async (...providers) => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={wxPusher} />
    </QueryClientProvider>
  );

  for (const provider of providers) {
    const picker = document.querySelector("input[id^='react-select'][id$='-input']") as HTMLInputElement;
    fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
    await act(async () => {
      fireEvent.click(await screen.findByText(provider));
    });
  }

  expect((screen.getByLabelText(/^Device Key/) as HTMLInputElement).value).toBe("");
  fireEvent.change(screen.getByLabelText(/^Server URL/), { target: { value: "https://api.day.app" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });
  expect(update).not.toHaveBeenCalled();
  expect(await screen.findByText("Required")).toBeTruthy();
});

const telegram: ServiceNotification = {
  id: 13,
  name: "Bot",
  enabled: true,
  type: "TELEGRAM",
  events: ["PUSH_APPROVED"],
  token: "<redacted>",
  channel: "123",
  topic: "9"
};

const selectType = async (label: string) => {
  const picker = document.querySelector("input[id^='react-select'][id$='-input']") as HTMLInputElement;
  fireEvent.keyDown(picker, { key: "ArrowDown", keyCode: 40 });
  await act(async () => {
    fireEvent.click(await screen.findByRole("option", { name: label }));
  });
};

const inputValue = (name: string) => (document.querySelector(`input[name='${name}']`) as HTMLInputElement).value;

test("changing the type drops the saved provider's fields", async () => {
  const update = vi.spyOn(APIClient.notifications, "update").mockResolvedValue(undefined as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={telegram} />
    </QueryClientProvider>
  );

  await selectType("Gotify");
  expect(inputValue("token")).toBe("");

  fireEvent.change(document.querySelector("input[name='host']") as HTMLInputElement, { target: { value: "https://gotify.example.com" } });
  fireEvent.change(document.querySelector("input[name='token']") as HTMLInputElement, { target: { value: "app-token" } });
  await act(async () => {
    fireEvent.click(screen.getByText("Save"));
  });

  expect(update).toHaveBeenCalledTimes(1);
  const submitted = update.mock.calls[0][0];
  expect(submitted).toMatchObject({ id: 13, type: "GOTIFY", host: "https://gotify.example.com", token: "app-token" });
  expect(submitted.channel).toBeUndefined();
  expect(submitted.topic).toBeUndefined();
});

test("changing back to the saved type restores its fields", async () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={telegram} />
    </QueryClientProvider>
  );

  await selectType("Gotify");
  await selectType("Telegram");

  expect(inputValue("token")).toBe("<redacted>");
  expect(inputValue("channel")).toBe("123");
});

test("picking the selected type again keeps the entered values", async () => {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationUpdateForm isOpen={true} toggle={() => {}} data={telegram} />
    </QueryClientProvider>
  );

  await selectType("Gotify");
  fireEvent.change(document.querySelector("input[name='token']") as HTMLInputElement, { target: { value: "app-token" } });
  await selectType("Gotify");

  expect(inputValue("token")).toBe("app-token");
});
