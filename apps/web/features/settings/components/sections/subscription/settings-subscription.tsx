"use client";

import dynamic from "next/dynamic";
import { useTranslations } from "next-intl";
import * as React from "react";
import { formatAccountBalance } from "@/features/settings/model/subscription-format";
import { Separator } from "@/components/ui/separator";
import { useSettingsBillingOverview } from "@/features/settings/hooks/use-settings-billing-overview";
import { useSettingsBillingUsageLog } from "@/features/settings/hooks/use-settings-billing-usage-log";
import { useAuthSession } from "@/shared/auth/auth-session-context";
import { SettingsPage, SettingsSectionHeader } from "@/shared/components/settings-layout";
import { type BillingDisplayOptions, normalizeBillingDisplayCurrency } from "@/entities/billing";
import { SubscriptionActivityHeatmapSkeleton } from "./subscription-activity-heatmap-skeleton";
import type { UsageTrendView } from "./subscription-trend";
import { SubscriptionUsageLog } from "./subscription-usage-log";

const SubscriptionTrend = dynamic(
  () => import("./subscription-trend").then((module) => module.SubscriptionTrend),
  {
    ssr: false,
    loading: () => <SubscriptionTrendSkeleton />,
  },
);

const SubscriptionActivityHeatmap = dynamic(
  () => import("./subscription-activity-heatmap").then((module) => module.SubscriptionActivityHeatmap),
  {
    ssr: false,
    loading: () => <SubscriptionActivityHeatmapSkeleton />,
  },
);

function SubscriptionTrendSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex h-9 items-center justify-between gap-3">
        <div className="h-4 w-28 rounded-full bg-muted/50" />
        <div className="h-7 w-24 rounded-full bg-muted/50" />
      </div>
      <div className="grid grid-cols-2 gap-2 text-xs md:grid-cols-4">
        {Array.from({ length: 4 }).map((_, index) => (
          <div key={`subscription-trend-skeleton-${index}`} className="rounded-md bg-muted/40 p-3">
            <div className="h-3 w-16 rounded-full bg-muted/60" />
            <div className="mt-2 h-4 w-20 rounded-full bg-muted/60" />
          </div>
        ))}
      </div>
      <div className="rounded-md bg-muted/35 p-3">
        <div className="h-[260px] rounded-md bg-muted/30" />
      </div>
    </div>
  );
}

export function SettingsSubscription() {
  const t = useTranslations("settings.subscriptionPage");
  const { accessToken } = useAuthSession();
  const { billingConfig, billingOverview, dailyUsage, monthlyUsage, billingLoading } = useSettingsBillingOverview(accessToken);
  const usageLog = useSettingsBillingUsageLog(accessToken);
  const [usageView, setUsageView] = React.useState<UsageTrendView>("daily");
  const billingDisplay = React.useMemo<BillingDisplayOptions>(
    () => ({ currency: normalizeBillingDisplayCurrency(billingConfig?.displayCurrency) }),
    [billingConfig?.displayCurrency],
  );
  return (
    <SettingsPage className="space-y-6">
      <SettingsSectionHeader title={t("title")} className="px-1" />
      <dl className="grid grid-cols-2 gap-4 px-1">
        <div>
          <dt className="text-sm text-muted-foreground">{t("usageBilling.balanceLabel")}</dt>
          <dd className="mt-1 font-semibold">{billingOverview ? formatAccountBalance(billingOverview.account?.balanceUSD ?? 0, billingDisplay) : "—"}</dd>
        </div>
        <div>
          <dt className="text-sm text-muted-foreground">{t("usageBilling.totalSpentLabel")}</dt>
          <dd className="mt-1 font-semibold">{billingOverview ? formatAccountBalance(billingOverview.totalSpentUSD, billingDisplay) : "—"}</dd>
        </div>
      </dl>
      <section className="space-y-6 px-0.5 md:space-y-7 xl:space-y-8 xl:px-1">
        <Separator />
        <SubscriptionActivityHeatmap accessToken={accessToken} />
        <Separator />
        <SubscriptionTrend
          dailyUsage={dailyUsage}
          monthlyUsage={monthlyUsage}
          loading={billingLoading}
          view={usageView}
          billingDisplay={billingDisplay}
          onViewChange={setUsageView}
        />
        <Separator />
        <SubscriptionUsageLog
          items={usageLog.items}
          total={usageLog.total}
          loading={usageLog.loading}
          page={usageLog.page}
          pageSize={usageLog.pageSize}
          query={usageLog.query}
          status={usageLog.status}
          sort={usageLog.sort}
          billingDisplay={billingDisplay}
          onQueryChange={usageLog.changeQuery}
          onStatusChange={usageLog.changeStatus}
          onSortChange={usageLog.changeSort}
          onRefresh={usageLog.refresh}
          onPageChange={usageLog.setPage}
          onPageSizeChange={usageLog.changePageSize}
        />
      </section>

    </SettingsPage>
  );
}
