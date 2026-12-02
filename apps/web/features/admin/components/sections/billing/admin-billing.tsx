"use client";

import { Separator } from "@/components/ui/separator";
import { BillingConfigSection } from "@/features/admin/components/sections/billing/billing-config";
import { BillingPricesSection } from "@/features/admin/components/sections/billing/billing-prices";
import { useAdminBillingReference } from "@/features/admin/hooks/use-admin-billing-reference";

export function AdminBillingPage() {
  const billing = useAdminBillingReference();

  return (
    <div className="space-y-8 pb-10">
      <BillingConfigSection
        billingConfig={billing.billingConfig}
        setBillingConfig={billing.setBillingConfig}
        loading={billing.loading}
      />

      <Separator className="mx-1 my-10" />
      <BillingPricesSection
        models={billing.models}
        pricingItems={billing.pricingItems}
        setPricingItems={billing.setPricingItems}
        loading={billing.loading}
      />

    </div>
  );
}
