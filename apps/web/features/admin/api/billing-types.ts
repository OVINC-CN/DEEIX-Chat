import type {
  BillingAccountDataResponse,
  BillingAccountResponse,
  BillingConfigDataResponse,
  BillingConfigRequest,
  BillingConfigResponse,
  ModelPricingDataResponse,
  ModelPricingResponse,
  OpenRouterOfficialPricingDataResponse,
  OpenRouterOfficialPricingItemResponse,
  UpdateBillingAccountBalanceRequest,
  UpsertModelPricingRequest,
} from "@deeix/api-contract";
import type { PagePayload } from "@/shared/api/common-types";

export type AdminModelPricingDTO = ModelPricingResponse;

export type UpsertAdminModelPricingRequest = UpsertModelPricingRequest;

export type AdminModelPricingData = Omit<ModelPricingDataResponse, "modelPricing"> & {
  modelPricing: AdminModelPricingDTO;
};

export type AdminOfficialPricingCatalogItemDTO = OpenRouterOfficialPricingItemResponse;

export type AdminOfficialPricingCatalogData = Omit<OpenRouterOfficialPricingDataResponse, "items"> & {
  items: AdminOfficialPricingCatalogItemDTO[];
};

export type AdminBillingConfigDTO = BillingConfigResponse;
export type UpdateAdminBillingConfigRequest = BillingConfigRequest;

export type AdminBillingConfigData = Omit<BillingConfigDataResponse, "config"> & {
  config: AdminBillingConfigDTO;
};

export type AdminBillingAccountDTO = BillingAccountResponse;

export type AdminBillingAccountData = Omit<BillingAccountDataResponse, "account"> & {
  account: AdminBillingAccountDTO;
};

export type UpdateAdminBillingAccountBalanceRequest = UpdateBillingAccountBalanceRequest;

export type AdminModelPricingPage = PagePayload<AdminModelPricingDTO>;
