"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { invalidateAdminReferenceDataCache, patchAdminBillingConfig } from "@/features/admin/api";
import type { AdminBillingConfigDTO } from "@/features/admin/api/billing-types";
import {
  formatBillingAmountInput,
} from "@/features/admin/model/billing-settings";
import { resolveAdminErrorMessage } from "@/features/admin/utils/admin-error";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

export type BillingDisplayCurrency = "USD" | "CNY";

type UseAdminBillingConfigOptions = {
  billingConfig: AdminBillingConfigDTO | null;
  setBillingConfig: React.Dispatch<React.SetStateAction<AdminBillingConfigDTO | null>>;
};

export function useAdminBillingConfig({
  billingConfig,
  setBillingConfig,
}: UseAdminBillingConfigOptions) {
  const t = useTranslations("adminBilling");
  const [saving, setSaving] = React.useState(false);
  const [prepaidAmount, setPrepaidAmount] = React.useState("0");
  const [savedPrepaidAmount, setSavedPrepaidAmount] = React.useState("0");

  const billingDisplayCurrency: BillingDisplayCurrency = billingConfig?.displayCurrency === "CNY" ? "CNY" : "USD";
  const billingPrepaidAmountUSD = billingConfig?.prepaidAmountUSD;

  React.useEffect(() => {
    if (billingPrepaidAmountUSD == null) {
      return;
    }
    const nextPrepaidAmount = formatBillingAmountInput(billingPrepaidAmountUSD);
    setPrepaidAmount(nextPrepaidAmount);
    setSavedPrepaidAmount(nextPrepaidAmount);
  }, [billingPrepaidAmountUSD]);

  const prepaidAmountChanged = prepaidAmount.trim() !== savedPrepaidAmount.trim();

  async function changeBillingDisplayCurrency(nextCurrency: BillingDisplayCurrency) {
    if (nextCurrency === billingDisplayCurrency) {
      return;
    }
    setSaving(true);
    const previous = billingDisplayCurrency;
    setBillingConfig((current) => current ? { ...current, displayCurrency: nextCurrency } : current);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        toast.error(t("toast.sessionExpired"), { description: t("toast.sessionExpiredDescription") });
        setBillingConfig((current) => current ? { ...current, displayCurrency: previous } : current);
        return;
      }
      const result = await patchAdminBillingConfig(token, {
        displayCurrency: nextCurrency,
      });
      setBillingConfig((current) => current ? { ...current, displayCurrency: result.config.displayCurrency } : result.config);
      invalidateAdminReferenceDataCache();
      toast.success(t("toast.displayCurrencySaved"));
    } catch (error) {
      setBillingConfig((current) => current ? { ...current, displayCurrency: previous } : current);
      toast.error(t("toast.displayCurrencySaveFailed"), { description: resolveAdminErrorMessage(error) });
    } finally {
      setSaving(false);
    }
  }

  async function saveBillingConfig() {
    const amount = Number(prepaidAmount);
    if (!Number.isFinite(amount) || amount < 0) {
      toast.error(t("toast.prepaidInvalid"), { description: t("toast.prepaidInvalidDescription") });
      return;
    }
    setSaving(true);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        toast.error(t("toast.sessionExpired"), { description: t("toast.sessionExpiredDescription") });
        return;
      }
      const result = await patchAdminBillingConfig(token, {
        prepaidAmountUSD: amount,
      });
      const nextAmount = formatBillingAmountInput(result.config.prepaidAmountUSD);
      setPrepaidAmount(nextAmount);
      setSavedPrepaidAmount(nextAmount);
      setBillingConfig((current) => current ? {
        ...current,
        prepaidAmountUSD: result.config.prepaidAmountUSD,
        prepaidAmountNanousd: result.config.prepaidAmountNanousd,
        displayCurrency: result.config.displayCurrency,
      } : result.config);
      invalidateAdminReferenceDataCache();
      toast.success(t("toast.billingConfigSaved"));
    } catch (error) {
      toast.error(t("toast.billingConfigSaveFailed"), { description: resolveAdminErrorMessage(error) });
    } finally {
      setSaving(false);
    }
  }

  return {
    saving,
    billingDisplayCurrency,
    prepaidAmount,
    setPrepaidAmount,
    prepaidAmountChanged,
    changeBillingDisplayCurrency,
    saveBillingConfig,
  };
}
