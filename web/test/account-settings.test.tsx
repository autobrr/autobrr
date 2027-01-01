/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import "@app/i18n";
import AccountSettings from "@screens/settings/Account";
import { AuthContext } from "@utils/Context";

afterEach(() => {
  cleanup();
  AuthContext.reset();
});

test("a broken profile picture falls back to the OpenID icon", () => {
  AuthContext.set({ isLoggedIn: true, username: "ze0s", authMethod: "oidc", profilePicture: "/avatar.png" });
  render(<AccountSettings />);

  fireEvent.error(screen.getByRole("img"));

  expect(screen.queryByRole("img")).toBeNull();
});
