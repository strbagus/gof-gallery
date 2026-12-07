package event

import (
	"github.com/gofiber/fiber/v3"
	"github.com/strbagus/gof-gallery/internal/middleware"
)

func RegisterRoutes(router fiber.Router) {
	app := router.Group("/events")

	app.Get("/", ListEvent)
	app.Get("/with-salt", middleware.AdminMiddleware, ListEventWithSalt)
	app.Get("/:slug", GetEventDetail)

	app.Post("/", middleware.AdminMiddleware, AddEvent)
	app.Put("/:slug", middleware.AdminMiddleware, UpdateEvent)
	app.Patch("/:slug/thumbnail", middleware.AdminMiddleware, SetEventThumbnail)
	app.Delete("/:slug", middleware.AdminMiddleware, DeleteEvent)

	token := app.Group("/:slug/tokens", middleware.AdminMiddleware)
	token.Post("/", GenerateToken)
	token.Get("/", ListTokens)
	token.Delete("/:token", RevokeToken)
}
