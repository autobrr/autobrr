/*
 * Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
 * SPDX-License-Identifier: GPL-2.0-or-later
 */

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSelector } from "@tanstack/react-form";
import { useTranslation } from "react-i18next";

import { APIClient } from "@api/APIClient";
import { OIDCSettingsQueryOptions } from "@api/queries";
import { SettingsKeys } from "@api/query_keys";
import { fieldErrors, useAppForm } from "@hooks/form";
import { useTestAction } from "@hooks/useTestAction";
import { WarningAlert } from "@components/alerts";
import { TestButton } from "@components/buttons/TestButton";
import { toast } from "@components/hot-toast";
import { PasswordField, SwitchGroup, TextField } from "@components/inputs";
import Toast from "@components/notifications/Toast";
import { baseUrl } from "@utils";

import { Section } from "./_components";

export function OIDCSettings() {
  const { t } = useTranslation("settings");
  const { data } = useQuery(OIDCSettingsQueryOptions());

  return (
    <Section title={t("oidc.title")} description={t("oidc.description")} noLeftPadding>
      {/* remount on new saved settings so the form starts from them */}
      {data && <OIDCForm key={JSON.stringify(data)} settings={data} />}
    </Section>
  );
}

function OIDCForm({ settings }: { settings: OIDCSettings }) {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const env = settings.env_overrides;

  const validate = (values: OIDCSettingsUpdate) => {
    const errors: Record<string, string> = {};
    if (!values.enabled)
      return errors;

    for (const name of ["issuer", "client_id", "redirect_url"] as const) {
      if (!values[name].trim())
        errors[name] = t("oidc.required");
    }

    if (!values.client_secret.trim() && !settings.client_secret_set)
      errors.client_secret = t("oidc.required");

    if (values.allowed_subject.trim() && values.allowed_email.trim())
      errors.allowed_email = t("oidc.onlyOneAllowedUser");

    return errors;
  };

  const saveMutation = useMutation({
    mutationFn: APIClient.config.updateOIDC,
    onSuccess: () => {
      toast.custom((toastInstance) => <Toast type="success" body={t("oidc.saved")} t={toastInstance} />);
      queryClient.invalidateQueries({ queryKey: SettingsKeys.oidc() });
    }
  });

  const test = useTestAction(APIClient.config.testOIDC, t("oidc.testPassed"));

  const form = useAppForm({
    defaultValues: {
      enabled: settings.enabled,
      issuer: settings.issuer,
      client_id: settings.client_id,
      client_secret: "",
      redirect_url: settings.redirect_url || `${window.location.origin}${baseUrl()}api/auth/oidc/callback`,
      disable_built_in_login: settings.disable_built_in_login,
      auto_redirect: settings.auto_redirect,
      allowed_subject: settings.allowed_subject,
      allowed_email: settings.allowed_email
    } as OIDCSettingsUpdate,
    validators: {
      onChange: ({ value }) => fieldErrors(validate(value))
    },
    onSubmit: ({ value, formApi }) => saveMutation.mutate(value, {
      // replacing one saved secret with another does not change the settings, so
      // no remount clears the field and a later save would send it again
      onSuccess: () => formApi.resetField("client_secret")
    })
  });

  const anyUserAllowed = useSelector(form.store, ({ values }) =>
    values.enabled && !values.allowed_subject.trim() && !values.allowed_email.trim());

  const needsOIDCLogin = !settings.can_disable_built_in_login && !settings.disable_built_in_login;

  const envNote = (name: keyof OIDCSettingsUpdate) =>
    env[name] ? t("oidc.setByEnv", { name: env[name] }) : undefined;

  const envHint = (name: keyof OIDCSettingsUpdate) => env[name] && (
    <p className="mt-1 text-sm text-gray-500 dark:text-gray-400 break-all">{envNote(name)}</p>
  );

  return (
    <form.AppForm>
      <form
        className="px-2 pb-6 space-y-6"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          form.handleSubmit();
        }}
      >
        {settings.restart_required && <WarningAlert text={t("oidc.restartRequired")} />}
        {Object.keys(env).length > 0 && (
          <WarningAlert
            alert={t("oidc.envTitle")}
            text={t("oidc.envWarning")}
            colors="text-blue-800 bg-blue-100 border border-blue-700 dark:border-none dark:bg-blue-200 dark:text-blue-800"
          />
        )}

        <SwitchGroup name="enabled" label={t("oidc.enabled")} description={envNote("enabled")} disabled={!!env.enabled} />

        <div className="grid sm:grid-cols-2 gap-x-10 gap-y-6">
          <div>
            <TextField name="issuer" label={t("oidc.issuer")} placeholder="https://auth.example.com" disabled={!!env.issuer} />
            {envHint("issuer")}
          </div>
          <div>
            <TextField name="redirect_url" label={t("oidc.redirectUrl")} disabled={!!env.redirect_url} tooltip={<p>{t("oidc.redirectUrlHelp")}</p>} />
            {envHint("redirect_url")}
          </div>
          <div>
            <TextField name="client_id" label={t("oidc.clientId")} autoComplete="off" disabled={!!env.client_id} />
            {envHint("client_id")}
          </div>
          <div>
            <PasswordField
              name="client_secret"
              label={t("oidc.clientSecret")}
              autoComplete="new-password"
              placeholder={settings.client_secret_set ? t("oidc.clientSecretSet") : undefined}
              disabled={!!env.client_secret}
            />
            {envHint("client_secret")}
          </div>
          <div>
            <TextField name="allowed_subject" label={t("oidc.allowedSubject")} disabled={!!env.allowed_subject} tooltip={<p>{t("oidc.allowedSubjectHelp")}</p>} />
            {envHint("allowed_subject")}
          </div>
          <div>
            <TextField name="allowed_email" label={t("oidc.allowedEmail")} disabled={!!env.allowed_email} tooltip={<p>{t("oidc.allowedEmailHelp")}</p>} />
            {envHint("allowed_email")}
          </div>
        </div>

        {anyUserAllowed && <WarningAlert text={t("oidc.anyUserAllowed")} />}

        <SwitchGroup
          name="auto_redirect"
          label={t("oidc.autoRedirect")}
          description={envNote("auto_redirect") ?? t("oidc.autoRedirectHelp")}
          disabled={!!env.auto_redirect}
        />
        <SwitchGroup
          name="disable_built_in_login"
          label={t("oidc.disableBuiltInLogin")}
          description={envNote("disable_built_in_login") ?? (needsOIDCLogin ? t("oidc.disableBuiltInLoginLocked") : t("oidc.disableBuiltInLoginHelp"))}
          disabled={!!env.disable_built_in_login || needsOIDCLogin}
        />

        <div className="flex justify-end">
          <TestButton status={test.status} label={t("oidc.test")} onClick={() => test.run(form.state.values.issuer)} />
          <button
            type="submit"
            disabled={saveMutation.isPending}
            className="flex items-center py-2 px-4 transition rounded-md shadow-xs text-sm font-medium text-white bg-blue-600 dark:bg-blue-600 hover:bg-blue-700 dark:hover:bg-blue-700 focus:outline-hidden focus:ring-2 focus:ring-offset-2 focus:ring-blue-500 dark:focus:ring-blue-500 cursor-pointer"
          >
            {t("account.save")}
          </button>
        </div>
      </form>
    </form.AppForm>
  );
}
