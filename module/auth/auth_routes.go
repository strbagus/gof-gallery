package auth

import (
	"github.com/gofiber/fiber/v3"
	"github.com/strbagus/gof-gallery/internal/middleware"
)

func RegisterRoutes(router fiber.Router) {
	app := router.Group("/auth")
	app.Get("/me", middleware.AdminMiddleware, GetMe)
}
