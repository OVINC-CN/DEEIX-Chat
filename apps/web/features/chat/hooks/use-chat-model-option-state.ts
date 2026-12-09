"use client";

import * as React from "react";
import {
  readCachedModelOptions,
  removeCachedModelOptions,
  subscribeCachedModelOptions,
  writeCachedModelOptions,
} from "@/features/chat/model/chat-model-options-cache";
import type { ChatModelOption } from "@/features/chat/types/chat-runtime";
import type { ConversationOptions } from "@/shared/api/conversation-types";

const getServerSnapshot = () => null;

export function useChatModelOptionState({
  selectedModel,
}: {
  selectedModel: ChatModelOption | null;
}) {
  const platformModelName = selectedModel?.platformModelName.trim() ?? "";
  const subscribe = React.useCallback(
    (onChange: () => void) => subscribeCachedModelOptions(platformModelName, onChange),
    [platformModelName],
  );
  const getSnapshot = React.useCallback(() => readCachedModelOptions(platformModelName), [platformModelName]);
  const options = React.useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);

  const setModelOptions = React.useCallback(
    (action: React.SetStateAction<ConversationOptions | null>) => {
      if (!platformModelName) return;
      const previous = readCachedModelOptions(platformModelName);
      const next = typeof action === "function" ? action(previous) : action;
      if (next === null) {
        removeCachedModelOptions(platformModelName);
      } else {
        writeCachedModelOptions(platformModelName, next);
      }
    },
    [platformModelName],
  );

  return {
    options,
    setModelOptions,
  };
}
