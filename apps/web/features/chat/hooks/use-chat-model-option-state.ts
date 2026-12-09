"use client";

import * as React from "react";
import {
  readCachedModelOptions,
  removeCachedModelOptions,
  subscribeCachedModelOptions,
  writeCachedModelOptions,
} from "@/features/chat/model/chat-model-options-cache";
import {
  cloneConversationOptions,
  isConversationOptionsObject,
} from "@/features/chat/model/conversation-options";
import type { ChatModelOption } from "@/features/chat/types/chat-runtime";
import type { ConversationOptions } from "@/shared/api/conversation-types";

const EMPTY_OPTIONS: ConversationOptions = {};
const getServerSnapshot = () => null;

export function useChatModelOptionState({
  selectedModel,
  refreshModelOption,
}: {
  selectedModel: ChatModelOption | null;
  refreshModelOption: (platformModelName: string) => Promise<ChatModelOption | null>;
}) {
  const platformModelName = selectedModel?.platformModelName.trim() ?? "";
  const defaultOptions = selectedModel?.defaultOptions ?? EMPTY_OPTIONS;
  const subscribe = React.useCallback(
    (onChange: () => void) => subscribeCachedModelOptions(platformModelName, onChange),
    [platformModelName],
  );
  const getSnapshot = React.useCallback(() => readCachedModelOptions(platformModelName), [platformModelName]);
  const options = React.useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot) ?? defaultOptions;

  const setModelOptions = React.useCallback(
    (action: React.SetStateAction<ConversationOptions>) => {
      if (!platformModelName) return;
      const previous = readCachedModelOptions(platformModelName) ?? defaultOptions;
      const next = typeof action === "function" ? action(previous) : action;
      writeCachedModelOptions(platformModelName, isConversationOptionsObject(next) ? next : EMPTY_OPTIONS);
    },
    [defaultOptions, platformModelName],
  );

  const resetModelOptions = React.useCallback(() => {
    if (platformModelName) removeCachedModelOptions(platformModelName);
  }, [platformModelName]);

  const restoreBackendDefaultModelOptions = React.useCallback(async () => {
    if (!platformModelName) {
      return null;
    }
    const refreshedModel = await refreshModelOption(platformModelName);
    return refreshedModel ? cloneConversationOptions(refreshedModel.defaultOptions) : null;
  }, [refreshModelOption, platformModelName]);

  return {
    options,
    setModelOptions,
    resetModelOptions,
    restoreBackendDefaultModelOptions,
  };
}
