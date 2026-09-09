package event

import (
	"github.com/gofiber/fiber/v3"
	"github.com/strbagus/gof-gallery/internal/middleware"
)

func RegisterRoutes(router fiber.Router) {
	app := router.Group("/events")

	protected := app.Group("/", middleware.AdminMiddleware)
	protected.Get("/with-salt", ListEventWithSalt)
	protected.Post("/", AddEvent)
	protected.Put("/:slug", UpdateEvent)
	protected.Delete("/:slug", DeleteEvent)

	token := protected.Group("/:slug/tokens")
	token.Post("/", GenerateToken)
	token.Get("/", ListTokens)
	token.Delete("/:token", RevokeToken)

	app.Get("/", ListEvent)
	app.Get("/:slug", GetEventDetail)
}
