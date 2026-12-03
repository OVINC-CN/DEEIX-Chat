import type {
  BillingAccountDataResponse,
  BillingConfigDataResponse,
  BillingOverviewDataResponse,
  UsageDailyModelResponse,
  UsageDailyResponse,
  UsageLedgerResponse,
  UsageMonthlyResponse,
} from "@deeix/api-contract";

export type BillingConfigData = BillingConfigDataResponse;
export type BillingOverviewData = BillingOverviewDataResponse;
export type BillingAccountData = BillingAccountDataResponse;
export type BillingUsageLedgerDTO = Omit<UsageLedgerResponse, "billingAt">;

export type BillingUsageMonthlyDTO = UsageMonthlyResponse;

export type BillingUsageDailyDTO = Omit<UsageDailyResponse, "models"> & {
  models: BillingUsageDailyModelDTO[];
};

export type BillingUsageDailyModelDTO = UsageDailyModelResponse;
