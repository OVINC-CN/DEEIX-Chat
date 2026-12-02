import { authedRequest } from "@/shared/api/authed-client";
import type { ModelOptionPolicy, NativeToolDefinition } from "@/shared/api/settings-types";
import { isRecord, readBoolean, } from "@/shared/lib/type-guards";

type ModelOptionPolicyResponse = {
  mode: string;
  allowedPathsJSON: string;
  deniedPathsJSON: string;
  nativeTools?: NativeToolDefinition[];
};


export type ChatContextPolicy = {
  contextCompactEnabled: boolean;
};


export type FeaturePolicy = {
  processTraceEnabled: boolean;
  /** Download page URL; empty when the entry is disabled. */
};

export async function getModelOptionPolicy(accessToken: string): Promise<ModelOptionPolicy> {
  const data = await authedRequest<ModelOptionPolicyResponse>(
    "/api/v1/settings/model-option-policy",
    { accessToken },
    true,
  );
  return {
    mode: data.mode,
    allowedPathsJSON: data.allowedPathsJSON,
    deniedPathsJSON: data.deniedPathsJSON,
    nativeTools: data.nativeTools ?? [],
  };
}


export async function getChatContextPolicy(accessToken: string): Promise<ChatContextPolicy> {
  return authedRequest<ChatContextPolicy>(
    "/api/v1/settings/chat-context-policy",
    { accessToken },
    true,
  );
}

/**
 * Reads the feature policy. Only fields present with the expected type are returned, so an
 * older server that lacks a field leaves the caller's default in place.
 */
export async function getFeaturePolicy(accessToken: string): Promise<Partial<FeaturePolicy>> {
  const data = await authedRequest<unknown>(
    "/api/v1/settings/feature-policy",
    { accessToken },
    true,
  );
  return parseFeaturePolicy(data);
}

function parseFeaturePolicy(data: unknown): Partial<FeaturePolicy> {
  if (!isRecord(data)) return {};
  const policy: Partial<FeaturePolicy> = {};
  const processTraceEnabled = readBoolean(data, "processTraceEnabled");
  if (processTraceEnabled !== undefined) policy.processTraceEnabled = processTraceEnabled;
  return policy;
}
