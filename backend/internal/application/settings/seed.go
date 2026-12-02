package settings

import (
	domainsettings "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/settings"
)

const (
	defaultAllowedMIMETypes = "image/jpeg,image/png,image/webp,image/gif,video/mp4,video/webm,video/quicktime,video/mpeg,audio/mpeg,audio/wav,audio/mp4,audio/aac,audio/ogg,audio/flac,audio/aiff,text/plain,text/markdown,text/csv,text/yaml,application/json,application/yaml,application/x-yaml,application/toml,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.ms-excel"
	defaultRAGModel         = "sentence-transformers/all-MiniLM-L6-v2"
)

// legacyDefaultAllowedMIMETypes 是历史版本的白名单默认值。数据库中仍是其中之一（管理员未改动过）时，
// 启动时升级为当前默认值；改动过的白名单保持不变。
var legacyDefaultAllowedMIMETypes = []string{
	// 不含视频。
	"image/jpeg,image/png,image/webp,image/gif,text/plain,text/markdown,text/csv,text/yaml,application/json,application/yaml,application/x-yaml,application/toml,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.ms-excel",
	// 含 mp4 / webm，不含音频。
	"image/jpeg,image/png,image/webp,image/gif,video/mp4,video/webm,text/plain,text/markdown,text/csv,text/yaml,application/json,application/yaml,application/x-yaml,application/toml,application/pdf,application/msword,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.ms-excel",
}

// obsoleteSettings 列出已从注册表移除、启动时需要从数据库清理的历史配置项。
func obsoleteSettings() []domainsettings.SystemSetting {
	return []domainsettings.SystemSetting{
		{Namespace: "billing", Key: "mode"},
		{Namespace: "billing", Key: "native_tool_billing_enabled"},
		{Namespace: "billing", Key: "native_tool_pricing_json"},
		{Namespace: "billing", Key: "usd_to_cny_rate"},
		{Namespace: "billing", Key: "payment_providers"},
		{Namespace: "billing", Key: "stripe_publishable_key"},
		{Namespace: "billing", Key: "stripe_secret_key"},
		{Namespace: "billing", Key: "stripe_webhook_secret"},
		{Namespace: "billing", Key: "epay_gateway_url"},
		{Namespace: "billing", Key: "epay_types"},
		{Namespace: "billing", Key: "epay_pid"},
		{Namespace: "billing", Key: "epay_key"},
		{Namespace: "chat", Key: "context_max_turns"},
		{Namespace: "chat", Key: "max_context_messages"},
		{Namespace: "chat", Key: "ui_components_enabled"},
		{Namespace: "chat", Key: "context_compact_enabled"},
		{Namespace: "chat", Key: "context_window_fallback_tokens"},
		{Namespace: "chat", Key: "context_compact_trigger_percent"},
		{Namespace: "chat", Key: "context_compact_preserve_recent_turns"},
		{Namespace: "file", Key: "full_context_limit_enabled"},
		{Namespace: "file", Key: "file_full_context_max_bytes"},
		{Namespace: "file", Key: "full_context_max_tokens"},
		{Namespace: "file", Key: "full_context_pdf_max_pages"},
		{Namespace: "chat", Key: "context_compact_highlights_per_role"},
		{Namespace: "chat", Key: "context_compact_snippet_chars"},
		{Namespace: "chat", Key: "compact_llm_enabled"},
		{Namespace: "chat", Key: "compact_task_model"},
		{Namespace: "chat", Key: "compact_async_enabled"},
		{Namespace: "chat", Key: "compact_max_failures"},
		{Namespace: "chat", Key: "compact_system_prompt"},
		{Namespace: "chat", Key: "compact_light_prompt"},
		{Namespace: "chat", Key: "context_token_budget_enabled"},
		{Namespace: "chat", Key: "context_artifact_retention_days"},

		{Namespace: "chat", Key: "skills_prompt"},
		{Namespace: "personal_provider", Key: "enabled"},
		{Namespace: "personal_provider", Key: "max_per_user"},
		{Namespace: "personal_provider", Key: "blocked_hosts"},
		{Namespace: "desktop", Key: "download_enabled"},
		{Namespace: "desktop", Key: "download_url"},
		{Namespace: "mcp", Key: "mcp_enable"},
		{Namespace: "mcp", Key: "mcp_tool_timeout_seconds"},
		{Namespace: "mcp", Key: "mcp_tool_retry_count"},
		{Namespace: "mcp", Key: "mcp_max_concurrent_calls"},
		{Namespace: "mcp", Key: "mcp_max_selected_tools_per_message"},
		{Namespace: "mcp", Key: "mcp_max_llm_calls_per_run"},
		{Namespace: "mcp", Key: "mcp_max_tool_calls_per_run"},
		{Namespace: "mcp", Key: "mcp_tool_prompt"},

		{Namespace: "knowledgebase", Key: "enabled"},
		{Namespace: "file", Key: "embedding_enabled"},
		{Namespace: "file", Key: "embedding_host"},
		{Namespace: "file", Key: "embedding_protocol"},
		{Namespace: "file", Key: "embedding_key"},
		{Namespace: "file", Key: "embedding_timeout_seconds"},
		{Namespace: "file", Key: "embedding_output_dimensions"},
		{Namespace: "file", Key: "embedding_dimensions_policy"},
		{Namespace: "file", Key: "embedding_normalize"},
		{Namespace: "file", Key: "embedding_model_signature"},
		{Namespace: "file", Key: "embed_trigger_on_upload"},
		{Namespace: "file", Key: "embed_chunk_size_tokens"},
		{Namespace: "file", Key: "embed_chunk_overlap_tokens"},
		{Namespace: "file", Key: "embed_batch_size"},
		{Namespace: "file", Key: "rag_top_k"},
		{Namespace: "file", Key: "rag_model"},
		{Namespace: "chat", Key: "rag_enabled"},
		{Namespace: "chat", Key: "rag_min_similarity"},
		{Namespace: "chat", Key: "rag_token_budget"},
		{Namespace: "chat", Key: "rag_fetch_multiplier"},
		{Namespace: "chat", Key: "rag_wait_ready_ms"},
		{Namespace: "chat", Key: "rag_query_history_turns"},
		{Namespace: "chat", Key: "rag_retrieval_cache_ttl_seconds"},
		{Namespace: "chat", Key: "rag_hybrid_enabled"},
		{Namespace: "chat", Key: "message_embedding_enabled"},
		{Namespace: "chat", Key: "semantic_context_enabled"},

		{Namespace: "mcp", Key: "mcp_connect_timeout_ms"},
		{Namespace: "mcp", Key: "mcp_tool_timeout_ms"},
		{Namespace: "chat", Key: "context_max_input_tokens"},
		{Namespace: "chat", Key: "context_compact_trigger_tokens"},
		{Namespace: "chat", Key: "process_trace_visible_to_user"},
		{Namespace: "chat", Key: "process_trace_store_upstream_think"},
		{Namespace: "chat", Key: "models_dev_enabled"},
		{Namespace: "chat", Key: "models_dev_url"},
	}
}
