package auth

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/strbagus/gof-gallery/internal/middleware"
	res "github.com/strbagus/gof-gallery/pkg/response"
)

// GetMe handles validating the authentication cookie and returning the JWT claims body.
// @Summary Get current user claims from JWT
// @Description Validate HttpOnly access_token cookie and return decoded JWT claims body.
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} response.JSONResponse{data=map[string]any} "Successfully retrieved user data"
// @Failure 401 {object} response.JSONResponse "Unauthorized"
// @Security CookieAuth
// @Router /auth/me [get]
func GetMe(c fiber.Ctx) error {
	tokenStr := c.Cookies("access_token")
	if tokenStr == "" {
		authHeader := c.Get("Authorization")
		if authHeader != "" && strings.HasPrefix(authHeader, "Bearer ") {
			tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
		}
	}

	if tokenStr == "" {
		return res.Error(c, fiber.StatusUnauthorized, "Token otentikasi tidak ditemukan", nil)
	}

	claims := jwt.MapClaims{}
	if middleware.UniAuthClient != nil {
		token, err := jwt.ParseWithClaims(tokenStr, claims, middleware.UniAuthClient.Keyfunc)
		if err != nil || !token.Valid {
			return res.Error(c, fiber.StatusUnauthorized, "Token tidak valid atau telah kedaluwarsa", nil)
		}
	} else {
		parser := jwt.NewParser()
		_, _, err := parser.ParseUnverified(tokenStr, claims)
		if err != nil {
			return res.Error(c, fiber.StatusUnauthorized, "Format token tidak valid", err.Error())
		}
		if exp, ok := claims["exp"].(float64); ok {
			if time.Now().Unix() > int64(exp) {
				return res.Error(c, fiber.StatusUnauthorized, "Token telah kedaluwarsa", nil)
			}
		}
	}

	return res.Success(c, "Berhasil mendapatkan data user", claims, nil)
}
