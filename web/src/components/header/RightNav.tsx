/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { Fragment, useState } from "react";
import { UserIcon } from "@heroicons/react/24/solid";
import { Menu, MenuButton, MenuItem, MenuItems, Transition } from "@headlessui/react";
import { useTranslation } from "react-i18next";

import { classNames } from "@utils";
import { OpenIdIcon } from "@components/Icons";

import { FOCUS_RING, RightNavProps } from "./_shared";
import { InboxMenu } from "./InboxMenu";
import { ThemeToggle } from "./ThemeToggle";

import { Cog6ToothIcon, ArrowLeftOnRectangleIcon } from "@heroicons/react/24/outline";
import { Link } from "@tanstack/react-router";
import { AuthContext } from "@utils/Context";

export const RightNav = (props: RightNavProps) => {
  const { t } = useTranslation("common");
  const [auth] = AuthContext.use();
  const [failedPicture, setFailedPicture] = useState<string>();
  const showAccount = auth.capabilities?.account_management ?? false;
  const showLogout = !!(auth.capabilities?.password_login || auth.capabilities?.oidc_login || auth.logoutUrl);

  return (
    <div className="hidden lg:block min-w-0">
      <div className="ml-6 flex items-center gap-2">
        <InboxMenu />
        <ThemeToggle />
        <Menu as="div" className="relative min-w-0">
          {({ open }) => (
            <>
              <MenuButton
                aria-label={auth.username ? t("userMenu.openFor", { username: auth.username }) : t("userMenu.open")}
                className={classNames(
                  "flex max-w-full items-center px-3 py-2 rounded-full text-sm font-medium transition duration-100 cursor-pointer",
                  "hover:text-gray-900 dark:hover:text-white hover:bg-gray-200 dark:hover:bg-gray-800",
                  open ? "bg-gray-200 dark:bg-gray-800 text-gray-900 dark:text-white" : "text-gray-600 dark:text-gray-500",
                  FOCUS_RING
                )}
              >
                <span className="flex min-w-0 items-center">
                  <span className="truncate">{auth.username}</span>
                  {auth.authMethod === 'oidc' ? (
                    auth.profilePicture && auth.profilePicture !== failedPicture ? (
                      <span className="relative shrink-0 ml-2 w-6 h-6 overflow-hidden rounded-full ring-1 ring-white dark:ring-gray-700">
                        <img
                          src={auth.profilePicture}
                          alt=""
                          className="object-cover w-full h-full transition-opacity duration-200"
                          onError={() => setFailedPicture(auth.profilePicture)}
                        />
                      </span>
                    ) : (
                      <OpenIdIcon className="shrink-0 ml-1 h-4 w-4 text-gray-500 dark:text-gray-500" />
                    )
                  ) : (
                    <UserIcon
                      className="shrink-0 ml-1 h-5 w-5"
                      aria-hidden="true"
                    />
                  )}
                </span>
              </MenuButton>
              <Transition
                show={open}
                as={Fragment}
                enter="transition ease-out duration-100"
                enterFrom="transform opacity-0 scale-95"
                enterTo="transform opacity-100 scale-100"
                leave="transition ease-in duration-75"
                leaveFrom="transform opacity-100 scale-100"
                leaveTo="transform opacity-0 scale-95"
              >
                <MenuItems
                  static
                  className="origin-top-right absolute right-0 mt-2 w-48 z-10 divide-y divide-gray-100 dark:divide-gray-750 rounded-md shadow-lg bg-white dark:bg-gray-800 border border-gray-250 dark:border-gray-775 focus:outline-hidden"
                >
                  {showAccount && (
                    <MenuItem>
                      {({ active }) => (
                        <Link
                          to="/settings/account"
                          className={classNames(
                            active
                              ? "bg-gray-100 dark:bg-gray-600"
                              : "",
                            "flex items-center transition rounded-t-md px-2 py-2 text-sm text-gray-900 dark:text-gray-200"
                          )}
                        >
                          <UserIcon
                            className="w-5 h-5 mr-1 text-gray-700 dark:text-gray-400"
                            aria-hidden="true"
                          />
                          {t("userMenu.account")}
                        </Link>
                      )}
                    </MenuItem>
                  )}
                  <MenuItem>
                    {({ active }) => (
                      <Link
                        to="/settings"
                        className={classNames(
                          active
                            ? "bg-gray-100 dark:bg-gray-600"
                            : "",
                          "flex items-center transition px-2 py-2 text-sm text-gray-900 dark:text-gray-200",
                          showAccount ? "" : "rounded-t-md",
                          showLogout ? "" : "rounded-b-md"
                        )}
                      >
                        <Cog6ToothIcon
                          className="w-5 h-5 mr-1 text-gray-700 dark:text-gray-400"
                          aria-hidden="true"
                        />
                        {t("userMenu.settings")}
                      </Link>
                    )}
                  </MenuItem>
                  {auth.logoutUrl && (
                    <MenuItem>
                      {({ active }) => (
                        <a
                          href={auth.logoutUrl}
                          className={classNames(
                            active
                              ? "bg-gray-100 dark:bg-gray-600"
                              : "",
                            "flex items-center transition rounded-b-md w-full px-2 py-2 text-sm text-gray-900 dark:text-gray-200 cursor-pointer"
                          )}
                        >
                          <ArrowLeftOnRectangleIcon
                            className="w-5 h-5 mr-1 text-gray-700 dark:text-gray-400"
                            aria-hidden="true"
                          />
                          {t("userMenu.logout")}
                        </a>
                      )}
                    </MenuItem>
                  )}
                  {showLogout && !auth.logoutUrl && (
                    <MenuItem>
                      {({ active }) => (
                        <button
                          onClick={(e) => {
                            e.preventDefault();
                            props.logoutMutation();
                          }}
                          className={classNames(
                            "cursor-pointer",
                            active
                              ? "bg-gray-100 dark:bg-gray-600"
                              : "",
                            "flex items-center transition rounded-b-md w-full px-2 py-2 text-sm text-gray-900 dark:text-gray-200 text-left"
                          )}
                        >
                          <ArrowLeftOnRectangleIcon
                            className="w-5 h-5 mr-1 text-gray-700 dark:text-gray-400"
                            aria-hidden="true"
                          />
                          {t("userMenu.logout")}
                        </button>
                      )}
                    </MenuItem>
                  )}
                </MenuItems>
              </Transition>
            </>
          )}
        </Menu>
      </div>
    </div>
  );
};
