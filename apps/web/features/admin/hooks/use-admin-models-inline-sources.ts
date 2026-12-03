"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import {
  deleteAdminLLMUpstreamModel,
  listAdminLLMModelUpstreamSources,
  updateAdminLLMModelUpstreamSource,
} from "@/features/admin/api";
import type {
  AdminLLMModelDTO,
  AdminLLMModelUpstreamSourceDTO,
  AdminLLMStatus,
} from "@/features/admin/api/llm-types";
import { resolveAdminErrorMessage } from "@/features/admin/utils/admin-error";
import { isAdminLLMSourceAvailable } from "@/features/admin/utils/llm-source-availability";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

export type InlineSourceEntry = {
  items: AdminLLMModelUpstreamSourceDTO[];
  loading: boolean;
};

export type InlineSourceTarget = {
  modelId: number;
  source: AdminLLMModelUpstreamSourceDTO;
};

type UseAdminModelsInlineSourcesOptions = {
  items: AdminLLMModelDTO[];
  onSourceAvailabilityChange?: (modelID: number, previousAvailable: boolean, nextAvailable: boolean) => void;
  onSourceDeleteChange?: (modelID: number, source: AdminLLMModelUpstreamSourceDTO, deleted: boolean) => void;
};

// Upstream sources shown in the expanded rows of the models table, with
// optimistic status updates that roll back on failure.
export function useAdminModelsInlineSources({
  items,
  onSourceAvailabilityChange,
  onSourceDeleteChange,
}: UseAdminModelsInlineSourcesOptions) {
  const t = useTranslations("adminModels");
  const [inlineSources, setInlineSources] = React.useState<Record<number, InlineSourceEntry>>({});
  const [deleteSourcePending, setDeleteSourcePending] = React.useState(false);
  // Mirrors state synchronously so a rapid re-expand does not refetch a row
  // whose load is already in flight.
  const inlineSourcesRef = React.useRef(inlineSources);

  React.useEffect(() => {
    inlineSourcesRef.current = inlineSources;
  }, [inlineSources]);

  const refreshInlineSources = React.useCallback(async (modelId: number) => {
    const token = await resolveAccessToken();
    if (!token) return;
    const data = await listAdminLLMModelUpstreamSources(token, modelId, {
      page: 1,
      pageSize: 100,
    });
    const nextEntry = { items: data.results, loading: false };
    inlineSourcesRef.current = {
      ...inlineSourcesRef.current,
      [modelId]: nextEntry,
    };
    setInlineSources((prev) => ({
      ...prev,
      [modelId]: nextEntry,
    }));
  }, []);

  /** Loads a row's sources the first time it is expanded; later expands reuse the cache. */
  const ensureInlineSources = React.useCallback(async (modelId: number) => {
    if (inlineSourcesRef.current[modelId]) {
      return;
    }
    const loadingEntry: InlineSourceEntry = { items: [], loading: true };
    inlineSourcesRef.current = {
      ...inlineSourcesRef.current,
      [modelId]: loadingEntry,
    };
    setInlineSources((prev) => ({
      ...prev,
      [modelId]: loadingEntry,
    }));
    try {
      await refreshInlineSources(modelId);
    } catch {
      const failedEntry: InlineSourceEntry = { items: [], loading: false };
      inlineSourcesRef.current = {
        ...inlineSourcesRef.current,
        [modelId]: failedEntry,
      };
      setInlineSources((prev) => ({
        ...prev,
        [modelId]: failedEntry,
      }));
    }
  }, [refreshInlineSources]);

  const handleInlineStatusToggle = React.useCallback(
    async (source: AdminLLMModelUpstreamSourceDTO, modelId: number) => {
      const token = await resolveAccessToken();
      if (!token) return;

      const nextStatus: AdminLLMStatus = source.status === "active" ? "inactive" : "active";
      const modelStatus = items.find((item) => item.id === modelId)?.status ?? "inactive";
      const nextSource = { ...source, status: nextStatus };
      const previousAvailable = isAdminLLMSourceAvailable(source, modelStatus);
      const nextAvailable = isAdminLLMSourceAvailable(nextSource, modelStatus);
      setInlineSources((prev) => ({
        ...prev,
        [modelId]: {
          ...(prev[modelId] ?? { items: [], loading: false }),
          items: (prev[modelId]?.items ?? []).map((item) =>
            item.id === source.id ? nextSource : item,
          ),
        },
      }));
      onSourceAvailabilityChange?.(modelId, previousAvailable, nextAvailable);
      try {
        const data = await updateAdminLLMModelUpstreamSource(token, modelId, source.id, {
          status: nextStatus,
        });
        setInlineSources((prev) => ({
          ...prev,
          [modelId]: {
            ...(prev[modelId] ?? { items: [], loading: false }),
            items: (prev[modelId]?.items ?? []).map((item) => (item.id === source.id ? data.source : item)),
          },
        }));
        toast.success(nextStatus === "inactive" ? t("toast.sourceDisabled") : t("toast.sourceEnabled"));
      } catch (error) {
        setInlineSources((prev) => ({
          ...prev,
          [modelId]: {
            ...(prev[modelId] ?? { items: [], loading: false }),
            items: (prev[modelId]?.items ?? []).map((item) => (item.id === source.id ? source : item)),
          },
        }));
        onSourceAvailabilityChange?.(modelId, nextAvailable, previousAvailable);
        toast.error(t("toast.operationFailed"), { description: resolveAdminErrorMessage(error) });
      }
    },
    [items, onSourceAvailabilityChange, t],
  );

  /** Resolves `true` once deleted so the caller can close the confirmation dialog. */
  const deleteInlineSource = React.useCallback(async (target: InlineSourceTarget): Promise<boolean> => {
    if (deleteSourcePending) {
      return false;
    }

    const token = await resolveAccessToken();
    if (!token) {
      toast.error(t("toast.sessionExpired"), { description: t("toast.signInAgain") });
      return false;
    }

    const { modelId, source } = target;
    const previousEntry = inlineSourcesRef.current[modelId] ?? { items: [], loading: false };
    setDeleteSourcePending(true);
    setInlineSources((prev) => ({
      ...prev,
      [modelId]: {
        ...(prev[modelId] ?? { items: [], loading: false }),
        items: (prev[modelId]?.items ?? []).filter((item) => item.id !== source.id),
      },
    }));
    onSourceDeleteChange?.(modelId, source, true);

    try {
      await deleteAdminLLMUpstreamModel(token, source.upstreamID, source.id);
      toast.success(t("toast.sourceDeleted"));
      return true;
    } catch (error) {
      setInlineSources((prev) => ({
        ...prev,
        [modelId]: previousEntry,
      }));
      onSourceDeleteChange?.(modelId, source, false);
      toast.error(t("toast.sourceDeleteFailed"), { description: resolveAdminErrorMessage(error) });
      return false;
    } finally {
      setDeleteSourcePending(false);
    }
  }, [deleteSourcePending, onSourceDeleteChange, t]);

  return {
    inlineSources,
    deleteSourcePending,
    ensureInlineSources,
    handleInlineStatusToggle,
    deleteInlineSource,
  };
}
