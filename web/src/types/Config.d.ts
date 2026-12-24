/*
 * Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

type LogLevel = "DEBUG" | "INFO" | "WARN" | "ERROR" | "TRACE";
type AuthMode = "builtin" | "oidc" | "forward" | "disabled";

interface AuthCapabilities {
  password_login: boolean;
  oidc_login: boolean;
  onboarding: boolean;
  account_management: boolean;
  api_key_management: boolean;
  proxy_guards: boolean;
}

interface Config {
  config_dir: string;
  application: string;
  database: string;
  host: string;
  port: number;
  log_level: LogLevel;
  log_path: string;
  log_max_size: number;
  log_max_backups: number;
  base_url: string;
  check_for_updates: boolean;
  auth_mode: AuthMode;
  auth_capabilities: AuthCapabilities;
  auth_logout_url?: string;
  version: string;
  commit: string;
  date: string;
}

interface ConfigUpdate {
  host?: string;
  port?: number;
  log_level?: string;
  log_path?: string;
  base_url?: string;
  check_for_updates?: boolean;
}

interface OIDCSettingsBase {
  enabled: boolean;
  issuer: string;
  client_id: string;
  redirect_url: string;
  disable_built_in_login: boolean;
  auto_redirect: boolean;
  allowed_subject: string;
  allowed_email: string;
}

interface OIDCSettingsUpdate extends OIDCSettingsBase {
  client_secret: string;
}

interface OIDCSettings extends OIDCSettingsBase {
  client_secret_set: boolean;
  env_overrides: Partial<Record<keyof OIDCSettingsUpdate, string>>;
  restart_required: boolean;
  can_disable_built_in_login: boolean;
}

interface LogFile {
  filename: string;
  size: string;
  updated_at: string;
}

interface LogFileResponse {
  files: LogFile[];
  count: number;
}