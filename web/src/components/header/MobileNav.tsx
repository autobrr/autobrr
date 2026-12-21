/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { useEffect } from "react";
import { Link, useRouter } from "@tanstack/react-router";
import { DisclosurePanel } from "@headlessui/react";
import { ArrowTopRightOnSquareIcon } from "@heroicons/react/24/solid";
import { useTranslation } from "react-i18next";

import { classNames } from "@utils";
import { AuthContext } from "@utils/Context";
import { ExternalLink } from "@components/ExternalLink";

import { FOCUS_RING, NAV_ROUTES } from "./_shared";
import type { RightNavProps } from "./_shared";

interface MobileMenuProps extends RightNavProps {
  close: () => void;
}

const MENU_ITEM = classNames(
  "block w-full px-3 py-2 rounded-md border shadow-xs text-base text-left cursor-pointer transition duration-100",
  "border-gray-300 dark:border-gray-700 bg-gray-100 dark:bg-gray-900 hover:bg-gray-200 dark:hover:bg-gray-800 dark:text-white",
  FOCUS_RING
);

const MobileMenu = ({ logoutMutation, close }: MobileMenuProps) => {
  const { t } = useTranslation("common");
  const router = useRouter();
  const [auth] = AuthContext.use();
  const showLogout = auth.capabilities?.password_login || auth.capabilities?.oidc_login;

  // The logo and the inbox navigate from outside the panel, possibly to the current page.
  // Search-only changes come from the page itself, and closing would steal its focus.
  useEffect(() => router.subscribe("onBeforeNavigate", ({ fromLocation, pathChanged, hrefChanged }) => {
    if (fromLocation && (pathChanged || !hrefChanged)) {
      close();
    }
  }), [router, close]);

  return (
    <div className="px-2 py-3 space-y-1 sm:px-3">
      {NAV_ROUTES.map((item) => (
        <Link
          key={item.path}
          activeOptions={{ exact: item.exact }}
          to={item.path}
          search={{}}
          params={{}}
          onClick={() => close()}
          className={MENU_ITEM}
          activeProps={{ className: "underline underline-offset-2 decoration-2 decoration-sky-500 font-bold text-black" }}
          inactiveProps={{ className: "font-medium" }}
        >
          {t(item.labelKey)}
        </Link>
      ))}
      <ExternalLink href="https://autobrr.com" className={classNames(MENU_ITEM, "font-medium")}>
        {t("nav.docs")}
        <ArrowTopRightOnSquareIcon className="inline ml-1 h-5 w-5" aria-hidden="true" />
      </ExternalLink>
      {auth.logoutUrl && (
        <a href={auth.logoutUrl} className={classNames(MENU_ITEM, "font-medium")}>
          {t("userMenu.logout")}
        </a>
      )}
      {showLogout && !auth.logoutUrl && (
        <button type="button" onClick={() => logoutMutation()} className={classNames(MENU_ITEM, "font-medium")}>
          {t("userMenu.logout")}
        </button>
      )}
    </div>
  );
};

export const MobileNav = ({ logoutMutation }: RightNavProps) => (
  <DisclosurePanel className="border-b border-gray-300 dark:border-gray-700 lg:hidden">
    {({ close }) => <MobileMenu logoutMutation={logoutMutation} close={close} />}
  </DisclosurePanel>
);
