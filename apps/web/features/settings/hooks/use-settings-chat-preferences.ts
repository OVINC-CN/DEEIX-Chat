"use client";

import * as React from "react";

import { useUserSettings } from "@/entities/user-settings";

type ChatPreferences = {
  autoGenerateTitle: boolean;
  autoGenerateLabels: boolean;
  autoExpandThinking: boolean;
  autoExpandToolCalls: boolean;
  deleteFilesByDefault: boolean;
};

const DEFAULT_CHAT_PREFERENCES: ChatPreferences = {
  autoGenerateTitle: true,
  autoGenerateLabels: true,
  autoExpandThinking: false,
  autoExpandToolCalls: false,
  deleteFilesByDefault: false,
};

function resolveChatPreferences(settings: Record<string, string>): ChatPreferences {
  return {
    autoGenerateTitle: true,
    autoGenerateLabels: true,
    autoExpandThinking: false,
    autoExpandToolCalls: false,
    deleteFilesByDefault: settings["chat.delete_conversation_files_by_default"] === "true",
  };
}

export function useSettingsChatPreferences(): ChatPreferences {
  const { settings, loaded } = useUserSettings();
  return React.useMemo(
    () => loaded ? resolveChatPreferences(settings) : DEFAULT_CHAT_PREFERENCES,
    [loaded, settings],
  );
}
