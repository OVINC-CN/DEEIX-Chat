package settings

import (
	appruntime "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/runtime"
)

type ServiceRuntimeResponse struct {
	Source        string `json:"source"`
	BaseURL       string `json:"baseURL"`
	ContainerName string `json:"containerName"`
	Image         string `json:"image"`
	Network       string `json:"network"`
	Status        string `json:"status"`
	Reachable     bool   `json:"reachable"`
	Message       string `json:"message"`
}

// EmbeddingIndexStatusResponse 表示全平台向量索引的状态分布。
func toServiceRuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return ServiceRuntimeResponse{
		Source:        view.Source,
		BaseURL:       view.BaseURL,
		ContainerName: view.ContainerName,
		Image:         view.Image,
		Network:       view.Network,
		Status:        view.Status,
		Reachable:     view.Reachable,
		Message:       view.Message,
	}
}

func toTikaRuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return toServiceRuntimeResponse(view)
}

func toDoclingRuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return toServiceRuntimeResponse(view)
}

func toTesseractRuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return toServiceRuntimeResponse(view)
}

func toRapidOCRRuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return toServiceRuntimeResponse(view)
}

func toMinerURuntimeResponse(view appruntime.ServiceRuntimeView) ServiceRuntimeResponse {
	return toServiceRuntimeResponse(view)
}
