/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { useEffect, useRef } from "react";
import { Disclosure, DisclosureButton, DisclosurePanel } from "@headlessui/react";
import {
  BarsArrowDownIcon,
  BellIcon,
  ChatBubbleLeftRightIcon,
  ChatBubbleOvalLeftEllipsisIcon,
  ChevronDownIcon,
  CogIcon,
  FolderArrowDownIcon,
  GlobeAltIcon,
  KeyIcon,
  RectangleStackIcon,
  RssIcon,
  Square3Stack3DIcon,
  UserCircleIcon
} from "@heroicons/react/24/outline";
import { Link, Outlet, useRouter, useRouterState } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import { classNames } from "@utils";
import { AuthContext } from "@utils/Context";

interface NavTabType {
  labelKey: string;
  href: string;
  icon: typeof CogIcon;
  exact?: boolean;
}

const subNavigation: NavTabType[] = [
  { labelKey: "nav.application", href: "/settings", icon: CogIcon, exact: true },
  { labelKey: "nav.logs", href: "/settings/logs", icon: Square3Stack3DIcon },
  { labelKey: "nav.indexers", href: "/settings/indexers", icon: KeyIcon },
  { labelKey: "nav.irc", href: "/settings/irc", icon: ChatBubbleLeftRightIcon },
  { labelKey: "nav.matrix", href: "/settings/matrix", icon: ChatBubbleOvalLeftEllipsisIcon },
  { labelKey: "nav.feeds", href: "/settings/feeds", icon: RssIcon },
  { labelKey: "nav.lists", href: "/settings/lists", icon: BarsArrowDownIcon },
  { labelKey: "nav.clients", href: "/settings/clients", icon: FolderArrowDownIcon },
  { labelKey: "nav.notifications", href: "/settings/notifications", icon: BellIcon },
  { labelKey: "nav.apiKeys", href: "/settings/api", icon: KeyIcon },
  { labelKey: "nav.proxies", href: "/settings/proxies", icon: GlobeAltIcon },
  { labelKey: "nav.releases", href: "/settings/releases", icon: RectangleStackIcon },
  { labelKey: "nav.account", href: "/settings/account", icon: UserCircleIcon }
  // {name: 'Regex Playground', href: 'regex-playground', icon: CogIcon, current: false}
  // {name: 'Rules', href: 'rules', icon: ClipboardCheckIcon, current: false},
];

interface NavLinkProps {
  item: NavTabType;
  onClick: () => void;
}

function SubNavLink({ item, onClick }: NavLinkProps) {
  const { t } = useTranslation("settings");
  // const { pathname } = useLocation();
  // const splitLocation = pathname.split("/");

  // we need to clean the / if it's a base root path
  return (
    <Link
      key={item.href}
      to={item.href}
      activeOptions={{ exact: item.exact }}
      search={{}}
      params={{}}
      onClick={onClick}
      // aria-current={splitLocation[2] === item.href ? "page" : undefined}
    >
      {({ isActive }) => {
        return (
          <span className={
            classNames(
              "transition group border-l-4 px-3 py-2 flex items-center text-sm font-medium",
              isActive
                ? "font-bold bg-blue-100 dark:bg-gray-700 border-sky-500 dark:border-blue-500 text-sky-700 dark:text-gray-200 hover:bg-blue-200 dark:hover:bg-gray-600 hover:text-sky-900 dark:hover:text-white"
                : "border-transparent text-gray-900 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-600 hover:text-gray-900 dark:hover:text-gray-300"
            )
          }>
            <item.icon
              className="text-gray-500 dark:text-gray-400 group-hover:text-gray-600 dark:group-hover:text-gray-300 shrink-0 -ml-1 mr-3 h-6 w-6"
              aria-hidden="true"
            />
            <span className="truncate">{t(item.labelKey)}</span>
          </span>
        )
      }}
    </Link>
  );
}

const isSettingsPath = (pathname: string) => pathname.toLowerCase().startsWith("/settings");

interface SettingsLinksProps extends SidebarNavProps {
  section: string;
  open: boolean;
  close: () => void;
}

function SettingsLinks({ subNavigation, section, open, close }: SettingsLinksProps) {
  const router = useRouter();
  const lastSection = useRef(section);

  // Covers browser back and forward. close() moves focus to the menu button, so skip it when already closed or leaving.
  useEffect(() => {
    if (lastSection.current === section) {
      return;
    }
    lastSection.current = section;
    if (open && isSettingsPath(router.state.location.pathname)) {
      close();
    }
  }, [router, section, open, close]);

  return subNavigation.map((item) => (
    <SubNavLink key={item.href} item={item} onClick={() => close()} />
  ));
}

interface SidebarNavProps {
  subNavigation: NavTabType[];
}

function SidebarNav({ subNavigation }: SidebarNavProps) {
  const { t } = useTranslation("settings");
  // Settings stays mounted while the next page loads, so keep naming the section that is still shown.
  // Routes match case-insensitively, but the location keeps the casing of the url.
  const pathname = useRouterState({
    select: ({ location, resolvedLocation }) =>
      (isSettingsPath(location.pathname) ? location : resolvedLocation ?? location).pathname.toLowerCase()
  });
  const current = subNavigation.find((item) => !item.exact && pathname.startsWith(item.href)) ?? subNavigation[0];

  return (
    <Disclosure as="aside" className="lg:py-2 lg:col-span-3 border-b lg:border-b-0 lg:border-r border-gray-150 dark:border-gray-725">
      {({ open }) => (
        <>
          <DisclosureButton className="lg:hidden flex w-full items-center px-4 py-3 rounded-t-lg text-sm font-bold text-gray-900 dark:text-gray-200 hover:bg-gray-100 dark:hover:bg-gray-700 focus:outline-hidden focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 cursor-pointer">
            <current.icon className="shrink-0 mr-3 h-6 w-6 text-gray-500 dark:text-gray-400" aria-hidden="true" />
            <span className="sr-only">{t("title")}: </span>
            <span className="truncate">{t(current.labelKey)}</span>
            <ChevronDownIcon className={classNames("ml-auto shrink-0 h-5 w-5 transition-transform", open ? "rotate-180" : "")} aria-hidden="true" />
          </DisclosureButton>
          {/* static keeps the links mounted, since the sidebar is always visible from lg up */}
          <DisclosurePanel static as="nav" className={classNames("space-y-1 pb-2 lg:block lg:pb-0", open ? "" : "hidden")}>
            {({ close }) => <SettingsLinks subNavigation={subNavigation} section={current.href} open={open} close={close} />}
          </DisclosurePanel>
        </>
      )}
    </Disclosure>
  );
}

export function Settings() {
  const { t } = useTranslation("settings");
  const auth = AuthContext.get();
  const visibleNavigation = auth.capabilities?.account_management
    ? subNavigation
    : subNavigation.filter((item) => item.href !== "/settings/account");

  return (
    <main>
      <div className="my-6 max-w-(--breakpoint-xl) mx-auto px-4 sm:px-6 lg:px-8">
        <h1 className="text-3xl font-bold text-black dark:text-white">{t("title")}</h1>
      </div>

      <div className="max-w-(--breakpoint-xl) mx-auto pb-6 px-2 sm:px-6 lg:pb-16 lg:px-8">
        <div className="bg-white dark:bg-gray-800 rounded-lg shadow-table border border-gray-250 dark:border-gray-775">
          <div className="lg:grid lg:grid-cols-12">
            <SidebarNav subNavigation={visibleNavigation}/>
              <Outlet />
          </div>
        </div>
      </div>
    </main>
  );
}
