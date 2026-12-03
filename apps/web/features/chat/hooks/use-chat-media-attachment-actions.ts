"use client";

import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "sonner";
import { toPendingAttachment } from "@/features/chat/model/message-submit";
import type { ChatModelOption, PendingAttachment } from "@/features/chat/types/chat-runtime";
import type { MessageAttachment } from "@/features/chat/types/messages";
import type { ConversationDTO } from "@/shared/api/conversation-types";
import type { FileObjectDTO } from "@/shared/api/file-types";

/**
 * Reusing generated media: start a new conversation for a generated image;
 * set a generated video as extension input and switch to a model that supports video extension; attach history files (with count limit checks).
 */
export function useChatMediaAttachmentActions({
  attachments,
  seedImageEdit,
  prependNewConversation,
  maxFilesPerMessage,
  modelOptions,
  selectedModel,
  selectedPlatformModelName,
  setAttachments,
  setSelectedPlatformModelName,
  releaseAttachments,
}: {
  attachments: PendingAttachment[];
  seedImageEdit: (conversationID: string, attachment: PendingAttachment) => void;
  prependNewConversation: (model: string) => Promise<ConversationDTO | null>;
  maxFilesPerMessage: number;
  modelOptions: ChatModelOption[];
  selectedModel: ChatModelOption | null;
  selectedPlatformModelName: string;
  setAttachments: React.Dispatch<React.SetStateAction<PendingAttachment[]>>;
  setSelectedPlatformModelName: (platformModelName: string) => void;
  releaseAttachments: (items: PendingAttachment[]) => void;
}) {
  const t = useTranslations("chat");

  const router = useRouter();
  const creatingImageEdit = React.useRef(false);
  const onEditGeneratedImageAttachment = React.useCallback(
    async (attachment: MessageAttachment, sourceModelName?: string) => {
      if (creatingImageEdit.current) return;
      const editModels = modelOptions.filter((item) => item.kinds.includes("image_edit"));
      const model = editModels.find((item) => item.platformModelName === selectedPlatformModelName)
        ?? editModels.find((item) => item.platformModelName === sourceModelName)
        ?? editModels[0];
      if (!model) {
        toast.error(t("submit.mediaInputBlocked.image_edit_unsupported"));
        return;
      }

      creatingImageEdit.current = true;
      try {
        const created = await prependNewConversation(model.platformModelName);
        if (!created) {
          toast.error(t("submit.createConversationFailed"));
          return;
        }
        seedImageEdit(created.publicID, { ...toPendingAttachment(attachment), imageEditSource: true });
        router.push(`/chat?conversation_id=${encodeURIComponent(created.publicID)}`);
      } catch {
        toast.error(t("submit.createConversationFailed"));
      } finally {
        creatingImageEdit.current = false;
      }
    },
    [modelOptions, prependNewConversation, router, seedImageEdit, selectedPlatformModelName, t],
  );

  const onExtendGeneratedVideoAttachment = React.useCallback(
    (attachment: MessageAttachment, sourceModelName?: string) => {
      const normalizedSourceModelName = sourceModelName?.trim() || "";
      const sourceModel = modelOptions.find(
        (item) =>
          item.platformModelName === normalizedSourceModelName &&
          item.videoExtension?.enabled,
      );
      const extensionModel =
        sourceModel ??
        (selectedModel?.videoExtension?.enabled ? selectedModel : undefined) ??
        modelOptions.find((item) => item.videoExtension?.enabled);

      if (!extensionModel) {
        toast.error(t("submit.mediaMode.blockedDescriptions.video_extension_unsupported"));
        return;
      }

      releaseAttachments(attachments);
      setAttachments([toPendingAttachment(attachment)]);
      if (extensionModel.platformModelName !== selectedPlatformModelName) {
        setSelectedPlatformModelName(extensionModel.platformModelName);
      }
    },
    [
      attachments,
      modelOptions,
      releaseAttachments,
      selectedModel,
      selectedPlatformModelName,
      setAttachments,
      setSelectedPlatformModelName,
      t,
    ],
  );

  const onAttachExistingFile = React.useCallback(
    (file: FileObjectDTO) => {
      const alreadyAttached = attachments.some((item) => item.fileID === file.fileID);
      if (alreadyAttached) {
        return;
      }
      if (maxFilesPerMessage > 0 && attachments.length >= maxFilesPerMessage) {
        toast.error(t("attachments.limitReached"), {
          description: t("attachments.maxUploadFiles", { count: maxFilesPerMessage }),
        });
        return;
      }
      setAttachments((previous) => {
        if (previous.some((item) => item.fileID === file.fileID)) {
          return previous;
        }
        return [
          ...previous,
          {
            fileID: file.fileID,
            fileName: file.fileName,
            mimeType: file.mimeType,
            detectedMime: file.detectedMIME,
            fileCategory: file.fileCategory,
            sizeBytes: file.sizeBytes,
            processingStatus: file.processingStatus,
            processingReady: file.processingReady,
            processingErrorCode: file.processingErrorCode,
            processingErrorMessage: file.processingErrorMessage,
            extractStatus: file.extractStatus,
            ocrUsed: false,
          },
        ];
      });
    },
    [attachments, maxFilesPerMessage, setAttachments, t],
  );

  return {
    onEditGeneratedImageAttachment,
    onExtendGeneratedVideoAttachment,
    onAttachExistingFile,
  };
}
