"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import {
  getAdminReferenceData,
} from "@/features/admin/api";
import type { AdminBillingConfigDTO, AdminModelPricingDTO } from "@/features/admin/api/billing-types";
import type { AdminLLMModelDTO } from "@/features/admin/api/llm-types";
import { resolveAdminErrorMessage } from "@/features/admin/utils/admin-error";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

export function useAdminBillingReference() {
  const t = useTranslations("adminBilling.toast");
  const [models, setModels] = React.useState<AdminLLMModelDTO[]>([]);
  const [pricingItems, setPricingItems] = React.useState<AdminModelPricingDTO[]>([]);
  const [billingConfig, setBillingConfig] = React.useState<AdminBillingConfigDTO | null>(null);
  const [loading, setLoading] = React.useState(true);

  const reload = React.useCallback(async () => {
    setLoading(true);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        toast.error(t("sessionExpired"), { description: t("sessionExpiredDescription") });
        return;
      }
      const referenceData = await getAdminReferenceData(token);
      setBillingConfig(referenceData.billingConfig.config);
      setModels(referenceData.models);
      setPricingItems(referenceData.modelPricing);
    } catch (error) {
      toast.error(t("loadFailed"), { description: resolveAdminErrorMessage(error) });
    } finally {
      setLoading(false);
    }
  }, [t]);

  React.useEffect(() => {
    void reload();
  }, [reload]);

  return {
    models,
    pricingItems,
    setPricingItems,
    billingConfig,
    setBillingConfig,
    loading,
  };
}
