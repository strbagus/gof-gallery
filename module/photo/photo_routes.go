package photo

import (
	"github.com/gofiber/fiber/v3"
	"github.com/strbagus/gof-gallery/internal/middleware"
)

func RegisterRoutes(router fiber.Router) {
	app := router.Group("/photos")
	app.Get("/admin/:slug", middleware.AdminMiddleware, AdminListPhoto)
	app.Get("/:slug", ListPhoto)
	app.Get("/:slug/original/:preview", GetOriginalPhoto)

	app.Post("/", middleware.AdminMiddleware, AddPhoto)
	app.Post("/upload", middleware.AdminMiddleware, UploadPhoto)
	app.Delete("/:slug/:preview", middleware.AdminMiddleware, DeletePhoto)
}
