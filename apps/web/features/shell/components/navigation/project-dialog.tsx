"use client";

import { useTranslations } from "next-intl";
import * as React from "react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogHeightTransition,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import type { ProjectDraft } from "@/features/shell/types/project";
import { useDialogSnapshot } from "@/shared/hooks/use-dialog-snapshot";



export function ProjectDialog({
  draft,
  setDraft,
  onOpenChange,
  onSubmit,
}: {
  draft: ProjectDraft | null;
  setDraft: React.Dispatch<React.SetStateAction<ProjectDraft | null>>;
  onOpenChange: (open: boolean) => void;
  onSubmit: () => void | Promise<void>;
}) {
  const t = useTranslations("recent.projects");
  const [submitting, setSubmitting] = React.useState(false);
  const stableDraft = useDialogSnapshot(draft);
  const open = Boolean(draft);
  const nameInputID = React.useId();
  const systemPromptInputID = React.useId();
  const dialogContentRef = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    if (!draft) {
      setSubmitting(false);
    }
  }, [draft]);

  const handleSubmit = React.useCallback<React.FormEventHandler<HTMLFormElement>>(
    async (event) => {
      event.preventDefault();
      if (!draft?.name.trim() || submitting) {
        return;
      }
      setSubmitting(true);
      try {
        await onSubmit();
      } finally {
        setSubmitting(false);
      }
    },
    [draft?.name, onSubmit, submitting],
  );


  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        ref={dialogContentRef}
        className="w-[calc(100vw-2rem)] gap-0 overflow-hidden p-0 sm:max-w-[720px]"
      >
        <DialogHeightTransition contentClassName="max-h-[min(86vh,760px)]">
          <DialogHeader className="shrink-0 px-4 py-4">
            <DialogTitle>{stableDraft?.publicID ? t("editTitle") : t("createTitle")}</DialogTitle>
            <DialogDescription>{stableDraft?.publicID ? t("editDescription") : t("createDescription")}</DialogDescription>
          </DialogHeader>

          <form className="flex min-h-0 flex-1 flex-col" onSubmit={handleSubmit}>
            <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-2">
              <div className="space-y-1">
                <label htmlFor={nameInputID} className="text-xs text-muted-foreground">
                  {t("nameLabel")}
                </label>
                <Input
                  id={nameInputID}
                  autoFocus
                  value={stableDraft?.name ?? ""}
                  maxLength={80}
                  placeholder={t("namePlaceholder")}
                  onChange={(event) => {
                    setDraft((current) => current ? { ...current, name: event.target.value } : current);
                  }}
                  disabled={submitting}
                  required
                />
              </div>
              <div className="space-y-1">
                <label htmlFor={systemPromptInputID} className="text-xs text-muted-foreground">
                  {t("systemPromptLabel")}
                </label>
                <Textarea
                  id={systemPromptInputID}
                  value={stableDraft?.systemPrompt ?? ""}
                  maxLength={12000}
                  placeholder={t("systemPromptPlaceholder")}
                  className="h-48 resize-none overflow-y-auto [field-sizing:fixed]"
                  onChange={(event) => {
                    setDraft((current) => current ? { ...current, systemPrompt: event.target.value } : current);
                  }}
                  disabled={submitting}
                />
              </div>

            </div>

            <DialogFooter className="shrink-0 px-4 py-3">
              <Button type="button" variant="ghost" onClick={() => onOpenChange(false)} disabled={submitting}>
                {t("cancel")}
              </Button>
              <Button type="submit" disabled={!draft?.name.trim() || submitting}>
                {t("save")}
              </Button>
            </DialogFooter>
          </form>
        </DialogHeightTransition>
      </DialogContent>
    </Dialog>
  );
}
