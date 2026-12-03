"use client";

import * as React from "react";

import { getAdminReferenceData } from "@/features/admin/api";
import type { AdminLLMModelDTO } from "@/features/admin/api/llm-types";
import { getModelOptionPolicy } from "@/shared/api/settings";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import type { NativeToolDefinition } from "@/entities/model";

type UseAdminModelsCapabilityContextOptions = {
  open: boolean;
  models: AdminLLMModelDTO[];
};

// Read-only context the model sheet's capability editor needs: native tools,
// the full model list for presets.
// Every failure keeps the previous/default value on purpose.
export function useAdminModelsCapabilityContext({ open, models }: UseAdminModelsCapabilityContextOptions) {
  const [nativeTools, setNativeTools] = React.useState<NativeToolDefinition[]>([]);
  const [capabilitySourceModels, setCapabilitySourceModels] = React.useState<AdminLLMModelDTO[]>(models);

  React.useEffect(() => {
    if (!open) {
      setNativeTools([]);
      setCapabilitySourceModels(models);
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const token = await resolveAccessToken();
        if (!token) {
          return;
        }
        const policy = await getModelOptionPolicy(token);
        if (!cancelled) {
          setNativeTools(policy.nativeTools);
        }
        const referenceData = await getAdminReferenceData(token);
        if (!cancelled) {
          setCapabilitySourceModels(referenceData.models);
        }
      } catch {
        if (!cancelled) {
          setNativeTools([]);
          setCapabilitySourceModels(models);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [models, open]);

  return { nativeTools, capabilitySourceModels };
}
