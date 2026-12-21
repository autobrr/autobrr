/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

interface NavItem {
  labelKey: string;
  path: string;
  exact?: boolean;
}

export interface RightNavProps {
  logoutMutation: () => void;
}

export interface MenuLinkProps {
  onNavigate?: () => void;
}

export const FOCUS_RING = "focus:outline-hidden focus-visible:ring-2 focus-visible:ring-blue-500";

export const ICON_BUTTON = `relative p-1.5 rounded-full text-gray-600 dark:text-gray-500 hover:text-gray-900 dark:hover:text-white hover:bg-gray-200 dark:hover:bg-gray-800 transition duration-100 cursor-pointer ${FOCUS_RING}`;

export const NAV_ROUTES: Array<NavItem> = [
  { labelKey: "nav.dashboard", path: "/", exact: true },
  { labelKey: "nav.filters", path: "/filters" },
  { labelKey: "nav.releases", path: "/releases" },
  { labelKey: "nav.settings", path: "/settings" },
  { labelKey: "nav.logs", path: "/logs" }
];
