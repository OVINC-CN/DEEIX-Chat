import assert from "node:assert/strict";
import test from "node:test";
import * as guards from "../shared/lib/type-guards.ts";
import { loadTypeScriptFixture } from "./typescript-fixture.mjs";

const guardDependencies = { "@/shared/lib/type-guards": guards };
const optionsModel = await loadTypeScriptFixture("features/chat/model/conversation-options.ts", guardDependencies);
const optionDependencies = { "@/features/chat/model/conversation-options": optionsModel };
const sharedReact = { useCallback: (callback) => callback };
const alpha = { platformModelName: "alpha:chat", kinds: ["chat"], defaultOptions: { temperature: 0.5 } };
const beta = { platformModelName: "beta", kinds: ["chat"], defaultOptions: { temperature: 0.7 } };
const alphaStorageKey = "deeix-chat:chat-model-options:alpha%3Achat";
const betaStorageKey = "deeix-chat:chat-model-options:beta";

function useTestStorage(t) {
  const entries = new Map();
  globalThis.window = Object.assign(new EventTarget(), {
    localStorage: {
      getItem: (key) => entries.get(key) ?? null,
      setItem: (key, raw) => entries.set(key, raw),
      removeItem: (key) => entries.delete(key),
    },
  });
  t.after(() => { delete globalThis.window; });
  return entries;
}

async function loadModelOptionState(refreshModelOption = async () => null) {
  const cache = await loadTypeScriptFixture("features/chat/model/chat-model-options-cache.ts", optionDependencies);
  const { useChatModelOptionState: readModelState } = await loadTypeScriptFixture("features/chat/hooks/use-chat-model-option-state.ts", {
    ...optionDependencies,
    "@/features/chat/model/chat-model-options-cache": cache,
    react: { ...sharedReact, useSyncExternalStore: (_subscribe, getSnapshot) => getSnapshot() },
  });
  return (selectedModel) => readModelState({ selectedModel, refreshModelOption });
}

async function loadChatSubmissionPlan() {
  const task = await loadTypeScriptFixture("features/chat/model/chat-task.ts", guardDependencies);
  const model = await loadTypeScriptFixture("entities/model/lib/model-controls.ts", guardDependencies);
  const controls = await loadTypeScriptFixture("features/chat/model/chat-model-controls.ts", {
    ...guardDependencies,
    "@/entities/model": model,
  });
  const messageSubmit = await loadTypeScriptFixture("features/chat/model/message-submit.ts");
  const branching = await loadTypeScriptFixture("features/chat/model/message-submit-branching.ts", {
    "@/features/chat/model/chat-thread": { toBranchKey: assert.fail },
    "@/features/chat/model/message-submit": messageSubmit,
    "@/shared/lib/secure-id": { createSecureUUID: () => "run" },
  });
  const { planChatSubmission } = await loadTypeScriptFixture("features/chat/model/message-submit-plan.ts", {
    ...optionDependencies,
    "@/features/chat/model/chat-task": task,
    "@/features/chat/model/chat-model-controls": controls,
    "@/features/chat/model/message-submit": messageSubmit,
    "@/features/chat/model/message-submit-branching": branching,
    "@/features/chat/model/message-submit-media": { resolveImageLoadingAspectRatio: assert.fail },
  });
  return (state, model, conversation = "new") => planChatSubmission({
    content: "Hello", currentAttachments: [], attachmentFallbackContent: "", uploading: false,
    maxFilesPerMessage: 1, modelOptions: [alpha, beta], selectedPlatformModelName: model.platformModelName,
    options: state(model).options, htmlVisualPromptEnabled: false, visibleConversationScopeKey: conversation,
    visibleBranchScopePath: [], visibleMessages: [], combinedMessages: [], activeStreams: [],
  });
}

test("saved parameters follow their model across switches, new conversations, and reloads", async (t) => {
  const storage = useTestStorage(t);
  storage.set(alphaStorageKey, JSON.stringify({ temperature: 0.2 }));
  const state = await loadModelOptionState();
  const submit = await loadChatSubmissionPlan();
  assert.deepEqual(state(alpha).options, { temperature: 0.2 });
  assert.deepEqual(state(beta).options, beta.defaultOptions);
  state(beta).setModelOptions({ temperature: 0.9, top_p: 0.8 });
  const editAlpha = state(alpha).setModelOptions;
  editAlpha((current) => ({ ...current, top_p: 0.6 }));
  editAlpha((current) => ({ ...current, max_tokens: 512 }));

  for (const [model, temperature] of [[alpha, 0.2], [beta, 0.9], [alpha, 0.2]]) {
    assert.equal(state(model).options.temperature, temperature);
    const result = submit(state, model, "existing");
    assert.equal(result.plan.platformModelName, model.platformModelName);
    assert.deepEqual(result.plan.sanitizedOptions, state(model).options);
  }
  assert.deepEqual(submit(state, alpha).plan.sanitizedOptions, { temperature: 0.2, top_p: 0.6, max_tokens: 512 });
  const reloaded = await loadModelOptionState();
  assert.deepEqual(submit(reloaded, beta).plan.sanitizedOptions, { temperature: 0.9, top_p: 0.8 });
  assert.deepEqual(reloaded(alpha).options, state(alpha).options);
});

test("loading defaults leaves saved options intact until only that model's reset is saved", async (t) => {
  const storage = useTestStorage(t);
  const latestAlpha = { ...alpha, defaultOptions: { temperature: 0.4 } };
  const state = await loadModelOptionState(async (name) => {
    assert.equal(name, alpha.platformModelName);
    return latestAlpha;
  });
  state(alpha).setModelOptions({ temperature: 0.2 });
  state(beta).setModelOptions({ temperature: 0.9 });
  const openedAlpha = state(alpha);
  assert.deepEqual(await openedAlpha.restoreBackendDefaultModelOptions(), latestAlpha.defaultOptions);
  assert.deepEqual(state(latestAlpha).options, { temperature: 0.2 });
  assert.deepEqual(state(beta).options, { temperature: 0.9 });

  openedAlpha.resetModelOptions();
  assert.equal(storage.has(alphaStorageKey), false);
  assert.equal(storage.get(betaStorageKey), '{"temperature":0.9}');
  assert.deepEqual(state(latestAlpha).options, latestAlpha.defaultOptions);
});

test("closing or switching models discards pending defaults and active failures can be retried", async () => {
  const restored = [];
  const errors = [];
  async function mountDialog(loadDefaults) {
    let dispose;
    const { useChatModelDefaultRestore: initializeRestore } = await loadTypeScriptFixture("features/chat/hooks/use-chat-model-default-restore.ts", {
      react: {
        ...sharedReact,
        useRef: (current) => ({ current }),
        useState: (current) => [current, () => {}],
        useLayoutEffect: (effect) => { dispose = effect(); },
      },
    });
    const actions = initializeRestore({
      open: true, loadDefaults, onRestore: (value) => restored.push(value), onError: (reason) => errors.push(reason),
    });
    return { ...actions, dispose };
  }

  const canceled = Promise.withResolvers();
  const closedDialog = await mountDialog(() => canceled.promise);
  const closedRequest = closedDialog.restore();
  closedDialog.cancel();
  canceled.resolve(alpha.defaultOptions);
  await closedRequest;

  const delayed = Promise.withResolvers();
  const alphaDialog = await mountDialog(() => delayed.promise);
  const alphaRequest = alphaDialog.restore();
  alphaDialog.dispose();
  const betaDialog = await mountDialog(async () => beta.defaultOptions);
  await betaDialog.restore();
  delayed.resolve(alpha.defaultOptions);
  await alphaRequest;
  assert.deepEqual(restored, [beta.defaultOptions]);

  let attempt = 0;
  const failingDialog = await mountDialog(async () => {
    if (attempt++ === 0) throw new Error("request failed");
    if (attempt === 2) return null;
    return beta.defaultOptions;
  });
  await failingDialog.restore();
  await failingDialog.restore();
  await failingDialog.restore();
  assert.deepEqual(errors, ["failed", "unavailable"]);
  assert.deepEqual(restored, [beta.defaultOptions, beta.defaultOptions]);
});

test("deleting an aspect ratio omits it from overrides and submitted options", async (t) => {
  const storage = useTestStorage(t);
  storage.set(alphaStorageKey, JSON.stringify({
    aspectRatio: "", generationConfig: { imageConfig: { aspectRatio: " ", imageSize: "1K" } },
    response_format: { aspect_ratio: "" }, text: { prefix: "" },
  }));
  const state = await loadModelOptionState();
  const submit = await loadChatSubmissionPlan();
  const expected = { generationConfig: { imageConfig: { imageSize: "1K" } }, text: { prefix: "" } };
  assert.deepEqual(state(alpha).options, expected);
  assert.deepEqual(submit(state, alpha).plan.sanitizedOptions, expected);

  const path = ["generationConfig", "imageConfig", "aspectRatio"];
  const changed = optionsModel.setVisualOptionAtPath(expected, path, "16:9");
  assert.equal(optionsModel.getOptionAtPath(changed, path), "16:9");
  const removed = optionsModel.setVisualOptionAtPath(changed, path, "");
  assert.deepEqual(removed, expected);
  state(alpha).setModelOptions(removed);
  assert.deepEqual(JSON.parse(storage.get(alphaStorageKey)), expected);
  assert.deepEqual(optionsModel.setVisualOptionAtPath({ temperature: 0.5 }, ["temperature"], null), {});

  const withDefaultRatio = { ...alpha, defaultOptions: { aspectRatio: "16:9" } };
  const cleared = optionsModel.setVisualOptionAtPath(withDefaultRatio.defaultOptions, ["aspectRatio"], "");
  state(withDefaultRatio).setModelOptions(cleared);
  assert.deepEqual(state(withDefaultRatio).options, {});
  assert.deepEqual(submit(state, withDefaultRatio).plan.sanitizedOptions, {});
});
