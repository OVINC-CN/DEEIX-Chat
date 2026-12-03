package auth

import (
	"strings"

	appauth "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/auth"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// Browsers receive refresh tokens in HttpOnly cookies. Mobile clients use native storage.
// ClientPlatformHeader 标识原生客户端平台的请求头。
const ClientPlatformHeader = "X-Client-Platform"

// isNativeClient 判断请求是否来自声明了原生平台、且 Origin 不是普通网页的客户端。
func isNativeClient(c *gin.Context) bool {
	platform := strings.ToLower(strings.TrimSpace(c.GetHeader(ClientPlatformHeader)))
	if platform != "mobile" {
		return false
	}
	return strings.TrimSpace(c.GetHeader("Origin")) == ""
}

// RefreshTokenRequest 原生客户端刷新请求体；浏览器客户端不携带请求体。
type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// readRefreshToken 按平台读取 refresh token：原生客户端只认请求体，浏览器只认 cookie。
// 不做交叉回退，避免两种投递方式混用导致凭据状态不一致。
func readRefreshToken(c *gin.Context) string {
	if isNativeClient(c) {
		var req RefreshTokenRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			return ""
		}
		return strings.TrimSpace(req.RefreshToken)
	}
	token, err := c.Cookie(refreshTokenCookieName)
	if err != nil {
		return ""
	}
	return token
}

// respondWithSession 写出登录/刷新成功响应，并按平台投递 refresh token。
func (h *Handler) respondWithSession(c *gin.Context, result *appauth.LoginResult) {
	resp := toLoginResponse(result)
	if isNativeClient(c) {
		resp.RefreshToken = result.RefreshToken
	} else {
		h.writeRefreshTokenCookie(c, result)
	}
	response.Success(c, resp)
}
