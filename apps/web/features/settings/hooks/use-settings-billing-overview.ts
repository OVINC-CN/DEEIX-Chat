import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "sonner";

import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import {
  getBillingConfig,
  getBillingOverview,
  listBillingDailyUsage,
  listBillingMonthlyUsage,
} from "@/shared/api/billing";
import type {
  BillingConfigData,
  BillingOverviewData,
  BillingUsageDailyDTO,
  BillingUsageMonthlyDTO,
} from "@/shared/api/billing-types";

export type BillingRuntimeConfig = BillingConfigData["config"];
export type BillingOverview = BillingOverviewData["overview"];

export function useSettingsBillingOverview(accessToken: string) {
  const t = useTranslations("settings.subscriptionPage");
  const resolveErrorMessage = useLocalizedErrorMessage();
  const [billingConfig, setBillingConfig] = React.useState<BillingRuntimeConfig | null>(null);
  const [billingOverview, setBillingOverview] = React.useState<BillingOverview | null>(null);
  const [dailyUsage, setDailyUsage] = React.useState<BillingUsageDailyDTO[]>([]);
  const [monthlyUsage, setMonthlyUsage] = React.useState<BillingUsageMonthlyDTO[]>([]);
  const [billingLoading, setBillingLoading] = React.useState(true);

  React.useEffect(() => {
    let mounted = true;
    setBillingLoading(true);
    void Promise.all([
      getBillingConfig(accessToken),
      getBillingOverview(accessToken),
      listBillingDailyUsage(accessToken),
      listBillingMonthlyUsage(accessToken, 12),
    ])
      .then(([configData, overviewData, dailyUsageData, monthlyUsageData]) => ({
        config: configData.config,
        overview: overviewData.overview,
        dailyUsage: dailyUsageData,
        monthlyUsage: monthlyUsageData,
      }))
      .then(({ config, overview, dailyUsage: nextDailyUsage, monthlyUsage: nextMonthlyUsage }) => {
        if (!mounted) return;
        setBillingConfig(config);
        setBillingOverview(overview);
        setDailyUsage(nextDailyUsage ?? []);
        setMonthlyUsage(nextMonthlyUsage ?? []);
      })
      .catch((error) => {
        if (mounted) toast.error(t("toasts.billingLoadFailed"), { description: resolveErrorMessage(error, t("toasts.retryLater")) });
      })
      .finally(() => {
        if (mounted) setBillingLoading(false);
      });
    return () => {
      mounted = false;
    };
  }, [accessToken, resolveErrorMessage, t]);

  return {
    billingConfig,
    billingOverview,
    dailyUsage,
    monthlyUsage,
    billingLoading,
  };
}
