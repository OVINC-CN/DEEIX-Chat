package conversation

import "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"

var (
	_ routeResolver              = (*channel.Service)(nil)
	_ defaultRouteResolver       = (*channel.Service)(nil)
	_ activeModelCatalogResolver = (*channel.Service)(nil)
)
