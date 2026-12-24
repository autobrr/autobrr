/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import "@app/i18n";
import { APIClient } from "@api/APIClient";
import AccountSettings from "@screens/settings/Account";
import { AuthContext } from "@utils/Context";

beforeEach(() => {
  window.APP = { baseUrl: "/" };
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  AuthContext.reset();
});

function renderAccount(settings: Partial<OIDCSettings> = {}) {
  vi.spyOn(APIClient.config, "getOIDC").mockResolvedValue({
    enabled: false,
    issuer: "",
    client_id: "",
    redirect_url: "",
    disable_built_in_login: false,
    auto_redirect: false,
    allowed_subject: "",
    allowed_email: "",
    client_secret_set: false,
    env_overrides: {},
    restart_required: false,
    can_disable_built_in_login: false,
    ...settings
  });

  render(
    <QueryClientProvider client={new QueryClient()}>
      <AccountSettings />
    </QueryClientProvider>
  );
}

test("a broken profile picture falls back to the OpenID icon", () => {
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "oidc", profilePicture: "/avatar.png" });
  renderAccount();

  fireEvent.error(screen.getByRole("img"));

  expect(screen.queryByRole("img")).toBeNull();
});

test("OIDC settings from the environment are locked and name their variable", async () => {
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "password" });
  renderAccount({ issuer: "https://auth.example.com", env_overrides: { issuer: "AUTOBRR__OIDC_ISSUER" } });

  expect((await screen.findByLabelText("Issuer URL")).hasAttribute("disabled")).toBe(true);
  expect(screen.getByText("Set by AUTOBRR__OIDC_ISSUER")).toBeTruthy();
  expect(screen.getByLabelText("Client ID").hasAttribute("disabled")).toBe(false);
});

test("password login can only be disabled after an OIDC login", async () => {
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "password" });
  renderAccount({ enabled: true });
  expect(await screen.findByText(/Log in with OpenID Connect after the last restart to unlock this/)).toBeTruthy();

  cleanup();
  renderAccount({ enabled: true, can_disable_built_in_login: true });
  expect(await screen.findByText("Only OpenID Connect can be used to log in.")).toBeTruthy();
});

test("saving OIDC settings fills in the redirect URL and requires a secret", async () => {
  const update = vi.spyOn(APIClient.config, "updateOIDC").mockResolvedValue();
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "password" });
  renderAccount({ enabled: true, issuer: "https://auth.example.com", client_id: "autobrr" });

  const secret = await screen.findByLabelText("Client secret");
  const save = screen.getAllByRole("button", { name: "Save" })[1];

  fireEvent.click(save);
  expect(await screen.findByText("Required")).toBeTruthy();
  expect(update).not.toHaveBeenCalled();

  fireEvent.change(secret, { target: { value: "s3cret" } });
  fireEvent.click(save);
  await waitFor(() => expect(update).toHaveBeenCalled());
  expect(update.mock.calls[0][0]).toMatchObject({
    client_secret: "s3cret",
    redirect_url: `${window.location.origin}/api/auth/oidc/callback`
  });
});

test("the client secret is cleared after saving", async () => {
  const update = vi.spyOn(APIClient.config, "updateOIDC").mockResolvedValue();
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "password" });
  renderAccount({ enabled: true, issuer: "https://auth.example.com", client_id: "autobrr", client_secret_set: true, restart_required: true });

  const secret = await screen.findByLabelText<HTMLInputElement>("Client secret");
  fireEvent.change(secret, { target: { value: "s3cret" } });
  fireEvent.click(screen.getAllByRole("button", { name: "Save" })[1]);

  await waitFor(() => expect(update).toHaveBeenCalled());
  await waitFor(() => expect(secret.value).toBe(""));
});
