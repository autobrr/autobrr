/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { Link } from '@tanstack/react-router'
import { useTranslation } from "react-i18next";

import { ArrowTopRightOnSquareIcon } from "@heroicons/react/24/solid";

import { classNames } from "@utils";

import { FOCUS_RING, NAV_ROUTES } from "./_shared";
import type { MenuLinkProps } from "./_shared";
import { ExternalLink } from "@components/ExternalLink";

import Logo from "@app/logo.svg?react";

const NAV_LINK = classNames(
  "flex items-center px-3 py-2 rounded-2xl text-sm whitespace-nowrap transition-colors duration-200",
  "hover:bg-gray-200 dark:hover:bg-gray-800 hover:text-gray-900 dark:hover:text-white",
  FOCUS_RING
);

const NAV_LINK_INACTIVE = "font-medium text-gray-600 dark:text-gray-500";

export const LeftNav = ({ onNavigate }: MenuLinkProps) => {
  const { t } = useTranslation("common");

  return (
    <div className="flex shrink-0 items-center">
      <Link to="/" aria-label="autobrr" onClick={onNavigate} className={classNames("shrink-0 rounded-md", FOCUS_RING)}>
        <Logo className="h-10" aria-hidden="true" />
      </Link>
      <div className="ml-3 hidden lg:flex items-center space-x-4">
        {NAV_ROUTES.map((item) => (
          <Link
            key={item.path}
            to={item.path}
            params={{}}
            className={NAV_LINK}
            activeProps={{ className: "font-bold text-black dark:text-gray-50" }}
            inactiveProps={{ className: NAV_LINK_INACTIVE }}
          >
            {t(item.labelKey)}
          </Link>
        ))}
        <ExternalLink href="https://autobrr.com" className={classNames(NAV_LINK, NAV_LINK_INACTIVE)}>
          {t("nav.docs")}
          <ArrowTopRightOnSquareIcon className="ml-1 h-5 w-5" aria-hidden="true" />
        </ExternalLink>
      </div>
    </div>
  );
};
