"use client";

import type * as React from "react";
import { Save } from "lucide-react";
import { useTranslations } from "next-intl";


import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { SpinnerLabel } from "@/components/ui/spinner";
import type { AdminBillingConfigDTO } from "@/features/admin/api/billing-types";
import { type BillingDisplayCurrency, useAdminBillingConfig } from "@/features/admin/hooks/use-admin-billing-config";
import {
  SettingsFieldItem,
  SettingsFieldList,
  SettingsFieldRow,
  SettingsSection,
} from "@/shared/components/settings-layout";
import { isOneOf } from "@/shared/lib/type-guards";

const BILLING_DISPLAY_CURRENCIES = ["USD", "CNY"] as const satisfies readonly BillingDisplayCurrency[];
const isBillingDisplayCurrency = isOneOf(BILLING_DISPLAY_CURRENCIES);

type BillingConfigSectionProps = {
  billingConfig: AdminBillingConfigDTO | null;
  setBillingConfig: React.Dispatch<React.SetStateAction<AdminBillingConfigDTO | null>>;
  loading: boolean;
};

export function BillingConfigSection({
  billingConfig,
  setBillingConfig,
  loading,
}: BillingConfigSectionProps) {
  const t = useTranslations("adminBilling");
  const tActions = useTranslations("common.actions");
  const {
    saving,
    billingDisplayCurrency,
    prepaidAmount,
    setPrepaidAmount,
    prepaidAmountChanged,
    changeBillingDisplayCurrency,
    saveBillingConfig,
  } = useAdminBillingConfig({
    billingConfig,
    setBillingConfig,
  });

  const billingConfigActions = prepaidAmountChanged ? (
    <Button
      type="button"
      size="sm"
      disabled={loading || saving}
      onClick={() => void saveBillingConfig()}
    >
      {saving ? <SpinnerLabel>{tActions("saving")}</SpinnerLabel> : (
        <>
          <Save className="size-3.5" />
          {tActions("save")}
        </>
      )}
    </Button>
  ) : null;
  return (
    <SettingsSection title={t("billingConfig.title")} actions={billingConfigActions} className="px-1">
      <SettingsFieldList>
        <SettingsFieldItem index={0}>
          <SettingsFieldRow
            title={t("billingConfig.displayCurrency")}
            description={t("billingConfig.displayCurrencyDescription")}
          >
            <div className="w-full">
              <Select
                value={billingDisplayCurrency}
                onValueChange={(value) => {
                  if (isBillingDisplayCurrency(value)) void changeBillingDisplayCurrency(value);
                }}
                disabled={loading || saving}
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                  <SelectItem value="USD">{t("billingConfig.displayCurrencies.usd")}</SelectItem>
                  <SelectItem value="CNY">{t("billingConfig.displayCurrencies.cny")}</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </SettingsFieldRow>
        </SettingsFieldItem>
        <SettingsFieldItem index={1}>
          <SettingsFieldRow
            title={t("billingConfig.prepaidAmount")}
            description={t("billingConfig.prepaidAmountDescription")}
          >
            <div className="w-full">
              <Input
                type="number"
                min={0}
                step="0.01"
                value={prepaidAmount}
                className="text-right"
                disabled={loading || saving}
                onChange={(event) => setPrepaidAmount(event.target.value)}
              />
            </div>
          </SettingsFieldRow>
        </SettingsFieldItem>
      </SettingsFieldList>
    </SettingsSection>
  );
}
