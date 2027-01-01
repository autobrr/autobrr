/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { ComputerDesktopIcon, MoonIcon, SunIcon } from "@heroicons/react/24/outline";
import { useTranslation } from "react-i18next";

import { SettingsContext } from "@utils/Context";
import type { Theme } from "@utils/Context";

import { ICON_BUTTON } from "./_shared";

const NEXT_THEME: Record<Theme, Theme> = {
  light: "dark",
  dark: "system",
  system: "light"
};

const THEME_ICONS: Record<Theme, typeof MoonIcon> = {
  dark: MoonIcon,
  light: SunIcon,
  system: ComputerDesktopIcon
};

export const ThemeToggle = () => {
  const { t } = useTranslation("common");
  const theme = SettingsContext.useSelector((s) => s.theme);

  const labels: Record<Theme, string> = {
    light: t("theme.toggleLightToDark"),
    dark: t("theme.toggleDarkToSystem"),
    system: t("theme.toggleSystemToLight")
  };

  const toggleTheme = () => {
    SettingsContext.set((prev) => ({ ...prev, theme: NEXT_THEME[prev.theme] }));
  };

  const ThemeIcon = THEME_ICONS[theme];

  return (
    <button type="button" onClick={toggleTheme} className={ICON_BUTTON} title={labels[theme]}>
      <span className="sr-only">{labels[theme]}</span>
      <ThemeIcon className="h-5 w-5" aria-hidden="true" />
    </button>
  );
};
