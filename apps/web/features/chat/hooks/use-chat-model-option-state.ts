"use client";

import * as React from "react";
import {
  readCachedModelOptions,
  removeCachedModelOptions,
  subscribeCachedModelOptions,
  writeCachedModelOptions,
} from "@/features/chat/model/chat-model-options-cache";
import { isConversationOptionsObject } from "@/features/chat/model/conversation-options";
import type { ChatModelOption } from "@/features/chat/types/chat-runtime";
import type { ConversationOptions } from "@/shared/api/conversation-types";

const EMPTY_OPTIONS: ConversationOptions = {};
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
  const options = React.useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot) ?? EMPTY_OPTIONS;

  const setModelOptions = React.useCallback(
    (action: React.SetStateAction<ConversationOptions>) => {
      if (!platformModelName) return;
      const previous = readCachedModelOptions(platformModelName) ?? EMPTY_OPTIONS;
      const next = typeof action === "function" ? action(previous) : action;
      writeCachedModelOptions(platformModelName, isConversationOptionsObject(next) ? next : EMPTY_OPTIONS);
    },
    [platformModelName],
  );

  const resetModelOptions = React.useCallback(() => {
    if (platformModelName) removeCachedModelOptions(platformModelName);
  }, [platformModelName]);

  return {
    options,
    setModelOptions,
    resetModelOptions,
  };
}
