import type { AdminServiceRuntimeView } from "@/features/admin/api/admin-types";
import type { SettingsGrouped } from "@/shared/api/settings-types";
import { isOneOf } from "@/shared/lib/type-guards";

export type SettingsFieldType = "int" | "bool" | "string" | "password" | "textarea" | "select" | "tabs" | "multi-check" | "button";

export type VisibilityRule =
  | { field: string; equals: string }
  | { field: string; notEquals: string }
  | { field: string; nonEmpty: true }
  | { field: string; in: string[] }
  | { all: VisibilityRule[] }
  | { any: VisibilityRule[] };

export type ServiceName = "tika" | "docling" | "mineru" | "tesseract" | "rapidocr";

export type SettingsValueField = {
  namespace: string;
  key: string;
  label: string;
  description: string;
  type: SettingsFieldType;
  placeholder?: string;
  valueUnit?: "mb";
  options?: Array<{ label: string; value: string }>;
  visibleWhen?: VisibilityRule;
  subgroupKey?: string;
  subgroupTitle?: string;
  subgroupDescription?: string;
  runtimeService?: ServiceName;
};

export type SettingsField = SettingsValueField;

export type SettingsGroup = {
  key: string;
  title: string;
  description: string;
  fields: SettingsField[];
};

export type VisibleFieldBlock =
  | { kind: "field"; field: SettingsField }
  | {
      kind: "subgroup";
      key: string;
      title: string;
      description?: string;
      fields: SettingsField[];
    };

export type ServiceRuntimeData = AdminServiceRuntimeView;

export type ServiceState = {
  data: ServiceRuntimeData | null;
  loading: boolean;
  action: "" | "test";
};

export const EXTRACT_ENGINE_POLICIES = {
  BUILTIN: "builtin",
  TIKA: "tika",
  DOCLING: "docling",
  MINERU: "mineru",
} as const;

export const TIKA_SERVICE_SOURCES = {
  EXTERNAL: "external",
  MANAGED: "managed",
} as const;

export const OCR_ENGINES = {
  RAPIDOCR: "rapidocr",
  TESSERACT: "tesseract",
  PADDLE: "paddle",
  TENCENT: "tencent",
  ALIYUN: "aliyun",
  MISTRAL: "mistral",
  LLM: "llm",
} as const;


export const FULL_CONTEXT_LIMIT_MODES = {
  OFF: "false",
  ON: "true",
} as const;

export const MINERU_SERVICE_SOURCES = {
  CLOUD: "cloud",
  SELF_HOSTED: "self_hosted",
} as const;

export const MINERU_FILE_TYPES = {
  PDF: "pdf",
  WORD: "word",
  PRESENTATION: "presentation",
  EXCEL: "excel",
} as const;

export const DEFAULT_MINERU_FILE_TYPES = [
  MINERU_FILE_TYPES.PDF,
  MINERU_FILE_TYPES.WORD,
  MINERU_FILE_TYPES.PRESENTATION,
].join(",");

export type MinerUFileType = (typeof MINERU_FILE_TYPES)[keyof typeof MINERU_FILE_TYPES];
const isMinerUFileType = isOneOf(Object.values(MINERU_FILE_TYPES));

export type MinerUMIMERequirement = {
  type: MinerUFileType;
  format: string;
  mime: string;
};

const MINERU_MIME_REQUIREMENTS: Record<MinerUFileType, Record<string, MinerUMIMERequirement[]>> = {
  [MINERU_FILE_TYPES.PDF]: {
    cloud: [{ type: MINERU_FILE_TYPES.PDF, format: "PDF", mime: "application/pdf" }],
    self_hosted: [{ type: MINERU_FILE_TYPES.PDF, format: "PDF", mime: "application/pdf" }],
  },
  [MINERU_FILE_TYPES.WORD]: {
    cloud: [
      { type: MINERU_FILE_TYPES.WORD, format: "DOC", mime: "application/msword" },
      { type: MINERU_FILE_TYPES.WORD, format: "DOCX", mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document" },
    ],
    self_hosted: [
      { type: MINERU_FILE_TYPES.WORD, format: "DOCX", mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document" },
    ],
  },
  [MINERU_FILE_TYPES.PRESENTATION]: {
    cloud: [
      { type: MINERU_FILE_TYPES.PRESENTATION, format: "PPT", mime: "application/vnd.ms-powerpoint" },
      { type: MINERU_FILE_TYPES.PRESENTATION, format: "PPTX", mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation" },
    ],
    self_hosted: [
      { type: MINERU_FILE_TYPES.PRESENTATION, format: "PPTX", mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation" },
    ],
  },
  [MINERU_FILE_TYPES.EXCEL]: {
    cloud: [
      { type: MINERU_FILE_TYPES.EXCEL, format: "XLS", mime: "application/vnd.ms-excel" },
      { type: MINERU_FILE_TYPES.EXCEL, format: "XLSX", mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" },
    ],
    self_hosted: [
      { type: MINERU_FILE_TYPES.EXCEL, format: "XLSX", mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" },
    ],
  },
};

export const OCR_ENABLED_RULE: VisibilityRule = {
  any: [
    { field: "extract.image_ocr_enabled", equals: "true" },
    { field: "extract.pdf_ocr_fallback_enabled", equals: "true" },
  ],
};

export const SERVICE_LABELS: Record<ServiceName, string> = {
  tika: "Tika",
  docling: "Docling",
  mineru: "MinerU",
  tesseract: "Tesseract OCR",
  rapidocr: "RapidOCR",
};

export const SERVICE_DIRTY_FIELDS: Record<ServiceName, string[]> = {
  tika: ["extract.engine", "extract.tika_base_url", "extract.tika_timeout_seconds", "extract.tika_auth_token"],
  docling: ["extract.engine", "extract.docling_base_url", "extract.docling_timeout_seconds", "extract.docling_auth_token"],
  mineru: ["extract.engine", "extract.mineru_source", "extract.mineru_file_types", "extract.mineru_base_url", "extract.mineru_timeout_seconds", "extract.mineru_auth_token"],
  tesseract: ["extract.tesseract_ocr_base_url", "extract.tesseract_ocr_timeout_seconds", "extract.tesseract_ocr_auth_token"],
  rapidocr: ["extract.rapidocr_base_url", "extract.rapidocr_timeout_seconds", "extract.rapidocr_auth_token"],
};

export const INITIAL_SERVICE_STATES: Record<ServiceName, ServiceState> = {
  tika: { data: null, loading: false, action: "" },
  docling: { data: null, loading: false, action: "" },
  mineru: { data: null, loading: false, action: "" },
  tesseract: { data: null, loading: false, action: "" },
  rapidocr: { data: null, loading: false, action: "" },
};

export const SETTINGS_GROUPS: SettingsGroup[] = [
  {
    key: "uploadLimits",
    title: "Upload limits",
    description: "Controls attachment count, MIME allowlist, and file size limits for chat messages.",
    fields: [
      {
        namespace: "storage",
        key: "max_message_files",
        label: "Attachment limit",
        description: "Maximum number of attachments allowed in one chat message.",
        type: "int",
        placeholder: "Enter a count"
      },
      {
        namespace: "file",
        key: "allowed_mime_types",
        label: "Attachment MIME allowlist",
        description: "Allowed attachment MIME types. Separate multiple values with commas.",
        type: "textarea",
        placeholder: "MIME types, comma separated"
      },
      { namespace: "storage",
        key: "max_upload_file_bytes",
        label: "Default size limit",
        description: "Default size limit for a single attachment. The UI uses MB.",
        type: "int",
        valueUnit: "mb",
        placeholder: "Size limit (MB)"
      },
      {
        namespace: "storage",
        key: "user_storage_quota_bytes",
        label: "User storage quota",
        description: "Maximum total file storage per user. The UI uses MB; set 0 for unlimited.",
        type: "int",
        valueUnit: "mb",
        placeholder: "0 for unlimited"
      },
      {
        namespace: "file",
        key: "image_max_bytes",
        label: "Image size limit",
        description: "Override the size limit for image attachments. The UI uses MB; leave empty to use the default attachment limit.",
        type: "int",
        placeholder: "Leave empty to use the default attachment limit",
        valueUnit: "mb",
        subgroupKey: "upload_limits_override",
      },
      {
        namespace: "file",
        key: "doc_max_bytes",
        label: "Document size limit",
        description: "Override the size limit for document attachments. The UI uses MB; leave empty to use the default attachment limit.",
        type: "int",
        placeholder: "Leave empty to use the default attachment limit",
        valueUnit: "mb",
        subgroupKey: "upload_limits_override",
      },
    ],
  },
  {
    key: "extraction",
    title: "Content extraction",
    description: "Controls the primary extraction pipeline, shared OCR engine, and OCR activation scope.",
    fields: [
      {
        namespace: "extract",
        key: "engine",
        label: "Extraction engine",
        description: "Primary engine used for file content extraction.",
        type: "select",
        options: [
          { label: "Built-in", value: EXTRACT_ENGINE_POLICIES.BUILTIN },
          { label: "Tika", value: EXTRACT_ENGINE_POLICIES.TIKA },
          { label: "Docling", value: EXTRACT_ENGINE_POLICIES.DOCLING },
          { label: "MinerU", value: EXTRACT_ENGINE_POLICIES.MINERU },
        ],
      },
      {
        namespace: "extract",
        key: "tika_base_url",
        label: "Tika service URL *",
        description: "Apache Tika service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.TIKA },
        subgroupKey: "tika",
        runtimeService: "tika",
      },
      {
        namespace: "extract",
        key: "docling_base_url",
        label: "Docling service URL *",
        description: "Docling service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.DOCLING },
        subgroupKey: "docling",
        runtimeService: "docling",
      },
      {
        namespace: "extract",
        key: "docling_auth_token",
        label: "Docling auth key",
        description: "Auth key sent when calling the Docling service.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.DOCLING },
        subgroupKey: "docling",
      },
      {
        namespace: "extract",
        key: "docling_timeout_seconds",
        label: "Docling timeout",
        description: "Maximum wait time for one Docling parsing request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.DOCLING },
        subgroupKey: "docling",
      },
      {
        namespace: "extract",
        key: "mineru_source",
        label: "MinerU service type",
        description: "Choose MinerU cloud service or a self-hosted service.",
        type: "tabs",
        options: [
          { label: "Cloud", value: MINERU_SERVICE_SOURCES.CLOUD },
          { label: "Self-hosted", value: MINERU_SERVICE_SOURCES.SELF_HOSTED },
        ],
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.MINERU },
        subgroupKey: "mineru",
      },
      {
        namespace: "extract",
        key: "mineru_base_url",
        label: "MinerU service URL *",
        description: "MinerU service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.MINERU },
        subgroupKey: "mineru",
        runtimeService: "mineru",
      },
      {
        namespace: "extract",
        key: "mineru_file_types",
        label: "MinerU file types",
        description: "Select file categories sent to MinerU.",
        type: "multi-check",
        options: [
          { label: "PDF", value: MINERU_FILE_TYPES.PDF },
          { label: "Word", value: MINERU_FILE_TYPES.WORD },
          { label: "Presentation", value: MINERU_FILE_TYPES.PRESENTATION },
          { label: "Excel", value: MINERU_FILE_TYPES.EXCEL },
        ],
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.MINERU },
        subgroupKey: "mineru",
      },
      {
        namespace: "extract",
        key: "mineru_auth_token",
        label: "MinerU auth key",
        description: "Token or API key used when calling MinerU.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.MINERU },
        subgroupKey: "mineru",
      },
      {
        namespace: "extract",
        key: "mineru_timeout_seconds",
        label: "MinerU timeout",
        description: "Maximum wait time for one MinerU parsing request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.MINERU },
        subgroupKey: "mineru",
      },
      {
        namespace: "extract",
        key: "tika_auth_token",
        label: "Tika auth key",
        description: "Auth key sent when calling the Tika service.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.TIKA },
        subgroupKey: "tika",
      },
      {
        namespace: "extract",
        key: "tika_timeout_seconds",
        label: "Tika timeout",
        description: "Maximum wait time for one Tika parsing request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { field: "extract.engine", equals: EXTRACT_ENGINE_POLICIES.TIKA },
        subgroupKey: "tika",
      },
      {
        namespace: "extract",
        key: "image_ocr_enabled",
        label: "Image OCR",
        description: "Send image attachments through OCR and generate text for retrieval.",
        type: "bool",
      },
      {
        namespace: "extract",
        key: "pdf_ocr_fallback_enabled",
        label: "PDF OCR fallback",
        description: "Use OCR fallback when native PDF text extraction fails or has poor quality.",
        type: "bool",
      },
      {
        namespace: "extract",
        key: "ocr_engine",
        label: "OCR engine",
        description: "Shared OCR engine for image OCR and PDF OCR fallback.",
        type: "select",
        options: [
          { label: "Rapid OCR", value: OCR_ENGINES.RAPIDOCR },
          { label: "Tesseract OCR", value: OCR_ENGINES.TESSERACT },
          { label: "Paddle OCR", value: OCR_ENGINES.PADDLE },
          { label: "Tencent Cloud OCR", value: OCR_ENGINES.TENCENT },
          { label: "Alibaba Cloud OCR", value: OCR_ENGINES.ALIYUN },
          { label: "Mistral OCR", value: OCR_ENGINES.MISTRAL },
          { label: "LLM OCR", value: OCR_ENGINES.LLM },
        ],
        visibleWhen: OCR_ENABLED_RULE,
      },
      {
        namespace: "extract",
        key: "tesseract_ocr_base_url",
        label: "Tesseract OCR service URL *",
        description: "Tesseract OCR service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TESSERACT }] },
        subgroupKey: "tesseract_ocr",
        runtimeService: "tesseract",
      },
      {
        namespace: "extract",
        key: "tesseract_ocr_auth_token",
        label: "Tesseract OCR auth key",
        description: "Auth key sent when calling Tesseract OCR.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TESSERACT }] },
        subgroupKey: "tesseract_ocr",
      },
      {
        namespace: "extract",
        key: "tesseract_ocr_timeout_seconds",
        label: "Tesseract OCR timeout",
        description: "Maximum wait time for one Tesseract OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TESSERACT }] },
        subgroupKey: "tesseract_ocr",
      },
      {
        namespace: "extract",
        key: "rapidocr_base_url",
        label: "Rapid OCR service URL *",
        description: "Rapid OCR service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.RAPIDOCR }] },
        subgroupKey: "rapidocr",
        runtimeService: "rapidocr",
      },
      {
        namespace: "extract",
        key: "rapidocr_auth_token",
        label: "Rapid OCR auth key",
        description: "Auth key sent when calling Rapid OCR.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.RAPIDOCR }] },
        subgroupKey: "rapidocr",
      },
      {
        namespace: "extract",
        key: "rapidocr_timeout_seconds",
        label: "Rapid OCR timeout",
        description: "Maximum wait time for one Rapid OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.RAPIDOCR }] },
        subgroupKey: "rapidocr",
      },
      {
        namespace: "extract",
        key: "paddle_ocr_base_url",
        label: "Paddle OCR service URL *",
        description: "Paddle OCR service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.PADDLE }] },
        subgroupKey: "paddle_ocr",
      },
      {
        namespace: "extract",
        key: "paddle_ocr_auth_token",
        label: "Paddle OCR auth key",
        description: "Auth key sent when calling Paddle OCR.",
        type: "password",
        placeholder: "Auth key (optional)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.PADDLE }] },
        subgroupKey: "paddle_ocr",
      },
      {
        namespace: "extract",
        key: "paddle_ocr_timeout_seconds",
        label: "Paddle OCR timeout",
        description: "Maximum wait time for one Paddle OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.PADDLE }] },
        subgroupKey: "paddle_ocr",
      },
      {
        namespace: "extract",
        key: "tencent_ocr_secret_id",
        label: "Tencent Cloud SecretId *",
        description: "SecretId required for Tencent Cloud OCR API.",
        type: "string",
        placeholder: "SecretId",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TENCENT }] },
        subgroupKey: "tencent_ocr",
      },
      {
        namespace: "extract",
        key: "tencent_ocr_secret_key",
        label: "Tencent Cloud SecretKey *",
        description: "SecretKey required for Tencent Cloud OCR API.",
        type: "password",
        placeholder: "SecretKey",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TENCENT }] },
        subgroupKey: "tencent_ocr",
      },
      {
        namespace: "extract",
        key: "tencent_ocr_region",
        label: "Tencent Cloud region",
        description: "Request region for Tencent Cloud OCR API.",
        type: "string",
        placeholder: "Region",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TENCENT }] },
        subgroupKey: "tencent_ocr",
      },
      {
        namespace: "extract",
        key: "tencent_ocr_endpoint",
        label: "Tencent Cloud endpoint",
        description: "Endpoint for Tencent Cloud OCR API.",
        type: "string",
        placeholder: "Endpoint",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TENCENT }] },
        subgroupKey: "tencent_ocr",
      },
      {
        namespace: "extract",
        key: "tencent_ocr_timeout_seconds",
        label: "Tencent Cloud OCR timeout",
        description: "Maximum wait time for one Tencent Cloud OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.TENCENT }] },
        subgroupKey: "tencent_ocr",
      },
      {
        namespace: "extract",
        key: "aliyun_ocr_access_key_id",
        label: "Alibaba Cloud AccessKey ID *",
        description: "AccessKey ID required for Alibaba Cloud OCR API.",
        type: "string",
        placeholder: "AccessKey ID",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.ALIYUN }] },
        subgroupKey: "aliyun_ocr",
      },
      {
        namespace: "extract",
        key: "aliyun_ocr_access_key_secret",
        label: "Alibaba Cloud AccessKey Secret *",
        description: "AccessKey Secret required for Alibaba Cloud OCR API.",
        type: "password",
        placeholder: "AccessKey Secret",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.ALIYUN }] },
        subgroupKey: "aliyun_ocr",
      },
      {
        namespace: "extract",
        key: "aliyun_ocr_region",
        label: "Alibaba Cloud region",
        description: "Request region for Alibaba Cloud OCR API.",
        type: "string",
        placeholder: "Region",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.ALIYUN }] },
        subgroupKey: "aliyun_ocr",
      },
      {
        namespace: "extract",
        key: "aliyun_ocr_endpoint",
        label: "Alibaba Cloud endpoint",
        description: "Endpoint for Alibaba Cloud OCR API.",
        type: "string",
        placeholder: "Endpoint",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.ALIYUN }] },
        subgroupKey: "aliyun_ocr",
      },
      {
        namespace: "extract",
        key: "aliyun_ocr_timeout_seconds",
        label: "Alibaba Cloud OCR timeout",
        description: "Maximum wait time for one Alibaba Cloud OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.ALIYUN }] },
        subgroupKey: "aliyun_ocr",
      },
      {
        namespace: "extract",
        key: "mistral_ocr_base_url",
        label: "Mistral OCR service URL *",
        description: "Mistral OCR endpoint. Defaults to https://api.mistral.ai/v1/ocr.",
        type: "string",
        placeholder: "https://api.mistral.ai/v1/ocr",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.MISTRAL }] },
        subgroupKey: "mistral_ocr",
      },
      {
        namespace: "extract",
        key: "mistral_ocr_auth_token",
        label: "Mistral OCR API key *",
        description: "API key used when calling Mistral OCR.",
        type: "password",
        placeholder: "API Key",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.MISTRAL }] },
        subgroupKey: "mistral_ocr",
      },
      {
        namespace: "extract",
        key: "mistral_ocr_model",
        label: "Mistral OCR model *",
        description: "Mistral OCR model used for extraction.",
        type: "string",
        placeholder: "mistral-ocr-latest",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.MISTRAL }] },
        subgroupKey: "mistral_ocr",
      },
      {
        namespace: "extract",
        key: "mistral_ocr_timeout_seconds",
        label: "Mistral OCR timeout",
        description: "Maximum wait time for one Mistral OCR request, in seconds.",
        type: "int",
        placeholder: "60",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.MISTRAL }] },
        subgroupKey: "mistral_ocr",
      },
      {
        namespace: "extract",
        key: "llm_ocr_base_url",
        label: "LLM OCR service URL *",
        description: "OpenAI-compatible vision model service URL.",
        type: "string",
        placeholder: "Service URL",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.LLM }] },
        subgroupKey: "llm_ocr",
      },
      {
        namespace: "extract",
        key: "llm_ocr_auth_token",
        label: "LLM OCR auth key",
        description: "API key used when calling the LLM OCR service.",
        type: "password",
        placeholder: "API Key (optional)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.LLM }] },
        subgroupKey: "llm_ocr",
      },
      {
        namespace: "extract",
        key: "llm_ocr_model",
        label: "LLM OCR model *",
        description: "Vision model name used for OCR.",
        type: "string",
        placeholder: "Model name",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.LLM }] },
        subgroupKey: "llm_ocr",
      },
      {
        namespace: "extract",
        key: "llm_ocr_timeout_seconds",
        label: "LLM OCR timeout",
        description: "Maximum wait time for one LLM OCR request, in seconds.",
        type: "int",
        placeholder: "Timeout (seconds)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.LLM }] },
        subgroupKey: "llm_ocr",
      },
      {
        namespace: "extract",
        key: "llm_ocr_prompt",
        label: "LLM OCR prompt",
        description: "OCR instruction sent to the vision model.",
        type: "textarea",
        placeholder: "Prompt (optional)",
        visibleWhen: { all: [OCR_ENABLED_RULE, { field: "extract.ocr_engine", equals: OCR_ENGINES.LLM }] },
        subgroupKey: "llm_ocr",
      },
    ],
  },
  {
    key: "fullContext",
    title: "Full-text injection",
    description: "Controls whether extracted file text can be injected directly into context instead of using RAG.",
    fields: [
      {
        namespace: "file",
        key: "full_context_limit_enabled",
        label: "Full-text injection limits",
        description: "Enable byte, token, and PDF page limits for full-text injection.",
        type: "bool",
      },
      {
        namespace: "file",
        key: "file_full_context_max_bytes",
        label: "Full-text size limit",
        description: "Maximum extracted text size allowed for full-context injection. The UI uses MB; leave empty or use 0 for no size limit.",
        type: "int",
        valueUnit: "mb",
        placeholder: "Size limit (MB); empty or 0 means unlimited",
        visibleWhen: { field: "file.full_context_limit_enabled", equals: FULL_CONTEXT_LIMIT_MODES.ON },
      },
      {
        namespace: "file",
        key: "full_context_max_tokens",
        label: "Full-text token limit",
        description: "Maximum token budget allowed for full-context injection. Leave empty or use 0 for no token limit.",
        type: "int",
        placeholder: "Empty or 0 means unlimited",
        visibleWhen: { field: "file.full_context_limit_enabled", equals: FULL_CONTEXT_LIMIT_MODES.ON },
      },
      {
        namespace: "file",
        key: "full_context_pdf_max_pages",
        label: "Full-text page limit",
        description: "Maximum PDF pages allowed for full-context injection. Leave empty or use 0 for no page limit.",
        type: "int",
        placeholder: "Empty or 0 means unlimited",
        visibleWhen: { field: "file.full_context_limit_enabled", equals: FULL_CONTEXT_LIMIT_MODES.ON },
      },
    ],
  },

];

export function usesTika(policy: string): boolean {
  return policy === EXTRACT_ENGINE_POLICIES.TIKA;
}

export function resolveOCREngine(engine: string): string {
  switch (engine) {
    case OCR_ENGINES.TESSERACT:
      return OCR_ENGINES.TESSERACT;
    case OCR_ENGINES.PADDLE:
      return OCR_ENGINES.PADDLE;
    case OCR_ENGINES.TENCENT:
      return OCR_ENGINES.TENCENT;
    case OCR_ENGINES.ALIYUN:
      return OCR_ENGINES.ALIYUN;
    case OCR_ENGINES.MISTRAL:
      return OCR_ENGINES.MISTRAL;
    case OCR_ENGINES.LLM:
      return OCR_ENGINES.LLM;
    default:
      return OCR_ENGINES.RAPIDOCR;
  }
}

export function resolveMinerUSource(source: string): string {
  return source === MINERU_SERVICE_SOURCES.SELF_HOSTED ? MINERU_SERVICE_SOURCES.SELF_HOSTED : MINERU_SERVICE_SOURCES.CLOUD;
}

export function normalizeMinerUFileTypes(raw: string): string {
  const allowed = new Set<string>(Object.values(MINERU_FILE_TYPES));
  const selected: string[] = [];
  const source = raw.trim() ? raw : DEFAULT_MINERU_FILE_TYPES;
  for (const item of source.split(",")) {
    const value = item.trim().toLowerCase();
    if (!allowed.has(value) || selected.includes(value)) {
      continue;
    }
    selected.push(value);
  }
  return selected.length > 0 ? selected.join(",") : DEFAULT_MINERU_FILE_TYPES;
}

export function resolveMinerUDefaultBaseURL(source: string): string {
  return resolveMinerUSource(source) === MINERU_SERVICE_SOURCES.SELF_HOSTED
    ? "http://127.0.0.1:8000"
    : "https://mineru.net/api/v4";
}

export function resolveMinerUMIMERequirements(settings: Record<string, string>): MinerUMIMERequirement[] {
  const source = resolveMinerUSource(settings["extract.mineru_source"] ?? "");
  const selected = normalizeMinerUFileTypes(settings["extract.mineru_file_types"] ?? "").split(",");
  const result: MinerUMIMERequirement[] = [];
  for (const type of selected) {
    const requirements = isMinerUFileType(type) ? (MINERU_MIME_REQUIREMENTS[type][source] ?? []) : [];
    result.push(...requirements);
  }
  return result;
}

export function resolveMinerUFileTypeFormats(type: string, source: string): string[] {
  if (!isMinerUFileType(type)) return [];
  return (MINERU_MIME_REQUIREMENTS[type][resolveMinerUSource(source)] ?? []).map((item) => item.format);
}

export function parseAllowedMIMETypes(raw: string): Set<string> {
  const result = new Set<string>();
  for (const item of raw.split(",")) {
    const value = item.trim().toLowerCase();
    if (value) {
      result.add(value);
    }
  }
  return result;
}

export function resolveMissingMinerUMIMETypes(settings: Record<string, string>): MinerUMIMERequirement[] {
  const allowlist = settings["file.allowed_mime_types"] ?? "";
  if (!allowlist.trim()) {
    return [];
  }
  const allowed = parseAllowedMIMETypes(allowlist);
  return resolveMinerUMIMERequirements(settings).filter((item) => !allowed.has(item.mime.toLowerCase()));
}

export function mergeAllowedMIMETypes(raw: string, items: MinerUMIMERequirement[]): string {
  const existing = raw
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
  const seen = new Set(existing.map((item) => item.toLowerCase()));
  const merged = [...existing];
  for (const item of items) {
    const mime = item.mime.trim();
    if (!mime || seen.has(mime.toLowerCase())) {
      continue;
    }
    merged.push(mime);
    seen.add(mime.toLowerCase());
  }
  return merged.join(",");
}

export function isServiceDirty(
  name: ServiceName,
  settingsMap: Record<string, string>,
  savedMap: Record<string, string>,
): boolean {
  const dirty = SERVICE_DIRTY_FIELDS[name].some((field) => (settingsMap[field] ?? "") !== (savedMap[field] ?? ""));
  const ocrModeChanged =
    resolveOCREngine(settingsMap["extract.ocr_engine"] ?? "") !==
    resolveOCREngine(savedMap["extract.ocr_engine"] ?? "") ||
    (settingsMap["extract.image_ocr_enabled"] ?? "") !== (savedMap["extract.image_ocr_enabled"] ?? "") ||
    (settingsMap["extract.pdf_ocr_fallback_enabled"] ?? "") !== (savedMap["extract.pdf_ocr_fallback_enabled"] ?? "");
  return name === "tesseract" || name === "rapidocr" ? dirty || ocrModeChanged : dirty;
}

export function resolveFieldID(field: SettingsField): string {
  return `${field.namespace}.${field.key}`;
}

export function isSettingsValueField(field: SettingsField): field is SettingsValueField {
  return true;
}

export function matchesVisibilityRule(rule: VisibilityRule | undefined, settings: Record<string, string>): boolean {
  if (!rule) {
    return true;
  }
  if ("all" in rule) {
    return rule.all.every((item) => matchesVisibilityRule(item, settings));
  }
  if ("any" in rule) {
    return rule.any.some((item) => matchesVisibilityRule(item, settings));
  }

  const currentValue = settings[rule.field] ?? "";
  if ("equals" in rule) {
    return currentValue === rule.equals;
  }
  if ("notEquals" in rule) {
    return currentValue !== rule.notEquals;
  }
  if ("nonEmpty" in rule) {
    return currentValue.trim().length > 0;
  }
  if ("in" in rule) {
    return rule.in.includes(currentValue);
  }
  return true;
}

export function resolveVisibleFields(group: SettingsGroup, settings: Record<string, string>) {
  return group.fields.filter((field) => matchesVisibilityRule(field.visibleWhen, settings));
}

export function resolveVisibleFieldBlocks(group: SettingsGroup, settings: Record<string, string>): VisibleFieldBlock[] {
  const visibleFields = resolveVisibleFields(group, settings);
  const blocks: VisibleFieldBlock[] = [];
  for (const field of visibleFields) {
    if (!field.subgroupKey) {
      blocks.push({ kind: "field", field });
      continue;
    }
    const last = blocks[blocks.length - 1];
    if (last?.kind === "subgroup" && last.key === field.subgroupKey) {
      last.fields.push(field);
      continue;
    }
    blocks.push({
      kind: "subgroup",
      key: field.subgroupKey,
      title: field.subgroupTitle ?? field.subgroupKey,
      description: field.subgroupDescription,
      fields: [field],
    });
  }
  return blocks;
}

const BYTES_PER_MB = 1024 * 1024;

export function normalizeMBValue(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) {
    return "";
  }
  const bytes = Number(trimmed);
  if (!Number.isFinite(bytes)) {
    return trimmed;
  }
  const mb = bytes / BYTES_PER_MB;
  if (Number.isInteger(mb)) {
    return String(mb);
  }

  // Keep normal values compact while retaining enough precision for sub-MB limits.
  const compact = Number(mb.toFixed(6));
  if (Number.isSafeInteger(bytes) && Math.round(compact * BYTES_PER_MB) === bytes) {
    return String(compact);
  }
  return String(mb);
}

export function denormalizeMBValue(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) {
    return "";
  }
  const mb = Number(trimmed);
  if (!Number.isFinite(mb)) {
    return trimmed;
  }
  return String(Math.round(mb * BYTES_PER_MB));
}

export function flattenSettings(groups: SettingsGroup[], grouped: SettingsGrouped): Record<string, string> {
  const result: Record<string, string> = {};
  const fieldMap = new Map<string, SettingsValueField>();
  for (const group of groups) {
    for (const field of group.fields) {
      fieldMap.set(resolveFieldID(field), field);
    }
  }
  for (const [namespace, items] of Object.entries(grouped)) {
    for (const item of items) {
      const fieldID = `${namespace}.${item.key}`;
      const field = fieldMap.get(fieldID);
      const rawValue = item.value ?? "";
      result[fieldID] = field?.valueUnit === "mb" ? normalizeMBValue(rawValue) : rawValue;
    }
  }
  return result;
}

export function applySettingsDefaults(next: Record<string, string>): Record<string, string> {
  const result = { ...next };
  result["extract.tika_source"] = TIKA_SERVICE_SOURCES.EXTERNAL;
  result["extract.rapidocr_source"] = TIKA_SERVICE_SOURCES.EXTERNAL;
  result["extract.ocr_engine"] = resolveOCREngine(result["extract.ocr_engine"] ?? "");
  if (!["true", "false"].includes(result["extract.image_ocr_enabled"] ?? "")) {
    result["extract.image_ocr_enabled"] = "false";
  }
  if (!["true", "false"].includes(result["extract.pdf_ocr_fallback_enabled"] ?? "")) {
    result["extract.pdf_ocr_fallback_enabled"] = "false";
  }
  if (!["true", "false"].includes(result["file.full_context_limit_enabled"] ?? "")) {
    result["file.full_context_limit_enabled"] = FULL_CONTEXT_LIMIT_MODES.ON;
  }
  if (usesTika(result["extract.engine"] ?? "")) {
    if (!(result["extract.tika_timeout_seconds"] ?? "").trim()) {
      result["extract.tika_timeout_seconds"] = "60";
    }
  }
  if ((result["extract.engine"] ?? "") === EXTRACT_ENGINE_POLICIES.DOCLING) {
    if (!(result["extract.docling_timeout_seconds"] ?? "").trim()) {
      result["extract.docling_timeout_seconds"] = "60";
    }
  }
  if ((result["extract.engine"] ?? "") === EXTRACT_ENGINE_POLICIES.MINERU) {
    result["extract.mineru_source"] = resolveMinerUSource(result["extract.mineru_source"] ?? "");
    result["extract.mineru_file_types"] = normalizeMinerUFileTypes(result["extract.mineru_file_types"] ?? "");
    if (!(result["extract.mineru_timeout_seconds"] ?? "").trim()) {
      result["extract.mineru_timeout_seconds"] = "180";
    }
  }
  const ocrEngine = resolveOCREngine(result["extract.ocr_engine"] ?? "");
  if (ocrEngine === OCR_ENGINES.TESSERACT) {
    if (!(result["extract.tesseract_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.tesseract_ocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.RAPIDOCR) {
    if (!(result["extract.rapidocr_timeout_seconds"] ?? "").trim()) {
      result["extract.rapidocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.PADDLE) {
    if (!(result["extract.paddle_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.paddle_ocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.TENCENT) {
    if (!(result["extract.tencent_ocr_region"] ?? "").trim()) {
      result["extract.tencent_ocr_region"] = "ap-guangzhou";
    }
    if (!(result["extract.tencent_ocr_endpoint"] ?? "").trim()) {
      result["extract.tencent_ocr_endpoint"] = "ocr.tencentcloudapi.com";
    }
    if (!(result["extract.tencent_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.tencent_ocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.ALIYUN) {
    if (!(result["extract.aliyun_ocr_region"] ?? "").trim()) {
      result["extract.aliyun_ocr_region"] = "cn-hangzhou";
    }
    if (!(result["extract.aliyun_ocr_endpoint"] ?? "").trim()) {
      result["extract.aliyun_ocr_endpoint"] = "ocr-api.cn-hangzhou.aliyuncs.com";
    }
    if (!(result["extract.aliyun_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.aliyun_ocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.MISTRAL) {
    if (!(result["extract.mistral_ocr_base_url"] ?? "").trim()) {
      result["extract.mistral_ocr_base_url"] = "https://api.mistral.ai/v1/ocr";
    }
    if (!(result["extract.mistral_ocr_model"] ?? "").trim()) {
      result["extract.mistral_ocr_model"] = "mistral-ocr-latest";
    }
    if (!(result["extract.mistral_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.mistral_ocr_timeout_seconds"] = "60";
    }
  }
  if (ocrEngine === OCR_ENGINES.LLM) {
    if (!(result["extract.llm_ocr_timeout_seconds"] ?? "").trim()) {
      result["extract.llm_ocr_timeout_seconds"] = "60";
    }
  }
  return result;
}
