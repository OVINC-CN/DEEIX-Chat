"use client";

import * as React from "react";
import { useTranslations } from "next-intl";


import { Switch } from "@/components/ui/switch";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useSettingsChat } from "@/features/settings/hooks/use-settings-chat";
import { useFeaturePolicy } from "@/shared/hooks/use-feature-policy";
import {
  SettingsFieldList,
  SettingsFieldRow,
  SettingsPage,
  SettingsSection,
  SettingsSectionSeparator,
} from "@/shared/components/settings-layout";
import { platformModifierLabel, platformSendShortcut } from "@/shared/lib/platform-shortcuts";
import type { SendShortcut } from "@/features/settings/types/settings";



export function SettingsChat() {
  const t = useTranslations("settings.chatPage");
  const { settings, loading, handleBool, handleEnum } = useSettingsChat();
  const { processTraceEnabled } = useFeaturePolicy();
  const [modifierLabel, setModifierLabel] = React.useState<"Command" | "Ctrl">("Ctrl");
  const [modifierShortcut, setModifierShortcut] = React.useState<Exclude<SendShortcut, "enter">>("ctrl_enter");

  React.useEffect(() => {
    setModifierLabel(platformModifierLabel());
    setModifierShortcut(platformSendShortcut());
  }, []);

  const sendShortcutLabel = settings.sendShortcut === "enter" ? "Enter" : `${modifierLabel}+Enter`;

  return (
    <SettingsPage>
      <SettingsSection title={t("input.sectionTitle")}>
        <SettingsFieldList>
          <SettingsFieldRow
            title={t("input.shortcutTitle")}
            description={t("input.shortcutDescription", { shortcut: sendShortcutLabel })}
          >
            <Select
              value={settings.sendShortcut === "enter" ? "enter" : modifierShortcut}
              onValueChange={handleEnum("chat.send_on_enter")}
              disabled={loading}
            >
              <SelectTrigger size="sm" className="text-left md:text-right *:data-[slot=select-value]:flex-1 *:data-[slot=select-value]:justify-start md:*:data-[slot=select-value]:justify-end">
                <SelectValue />
              </SelectTrigger>
              <SelectContent align="start">
                <SelectItem value="enter">Enter</SelectItem>
                <SelectItem value={modifierShortcut}>{modifierLabel}+Enter</SelectItem>
              </SelectContent>
            </Select>
          </SettingsFieldRow>
          <div className="pt-4">
            <SettingsFieldRow
              title={t("input.restoreDraftTitle")}
              description={t("input.restoreDraftDescription")}
            >
              <Switch
                checked={settings.restoreDraftOnFailure}
                onCheckedChange={handleBool("chat.restore_draft_on_failure")}
                disabled={loading}
                aria-label={t("input.restoreDraftTitle")}
              />
            </SettingsFieldRow>
          </div>
          <div className="pt-4">
            <SettingsFieldRow
              title={t("input.preserveDraftTitle")}
              description={t("input.preserveDraftDescription")}
            >
              <Switch
                checked={settings.preserveConversationDrafts}
                onCheckedChange={handleBool("chat.preserve_conversation_drafts")}
                disabled={loading}
                aria-label={t("input.preserveDraftTitle")}
              />
            </SettingsFieldRow>
          </div>
          <div className="pt-4">
            <SettingsFieldRow
              title={t("input.deleteFilesDefaultTitle")}
              description={t("input.deleteFilesDefaultDescription")}
            >
              <Switch
                checked={settings.deleteFilesByDefault}
                onCheckedChange={handleBool("chat.delete_conversation_files_by_default")}
                disabled={loading}
                aria-label={t("input.deleteFilesDefaultTitle")}
              />
            </SettingsFieldRow>
          </div>
        </SettingsFieldList>
      </SettingsSection>

      <SettingsSectionSeparator />

      {processTraceEnabled ? (
        <SettingsSection title={t("display.sectionTitle")}>
            <SettingsFieldList>
              <SettingsFieldRow title={t("display.processTraceTitle")} description={t("display.processTraceDescription")}>
                <Switch
                  checked={settings.showProcessTrace}
                  onCheckedChange={handleBool("chat.show_process_trace")}
                  disabled={loading}
                  aria-label={t("display.processTraceTitle")}
                />
              </SettingsFieldRow>
            </SettingsFieldList>
          </SettingsSection>
      ) : null}
    </SettingsPage>
  );
}
