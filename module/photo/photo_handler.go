package photo

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/strbagus/gof-gallery/internal/s3"
	"github.com/strbagus/gof-gallery/module/event"
	res "github.com/strbagus/gof-gallery/pkg/response"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

// ListPhoto handles listing photos for a specific event slug.
// @Summary List photos by event slug
// @Description Get a paginated list of photos associated with an event slug. If the event is private, a valid token must be provided via ?token query parameter.
// @Tags photos
// @Accept json
// @Produce json
// @Param slug path string true "Event Slug"
// @Param token query string false "Access token for private events"
// @Param page query int false "Page number" default(1)
// @Param limit query int false "Number of items per page" default(10)
// @Success 200 {object} response.JSONResponse{data=[]photo.Photo,metadata=response.Metadata} "Successfully retrieved photos"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 403 {object} response.JSONResponse "Forbidden"
// @Failure 404 {object} response.JSONResponse "Event not found"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Router /photos/{slug} [get]
func ListPhoto(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return res.Error(c, fiber.StatusBadRequest, "Slug event tidak boleh kosong", nil)
	}

	salt, isPrivate, err := event.GetEventSaltBySlug(c.Context(), slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res.Error(c, fiber.StatusNotFound, "Event tidak ditemukan", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat memeriksa event", err.Error())
	}

	f := new(ListPhotoRequest)

	if err := c.Bind().Query(f); err != nil {
		return res.Error(c, fiber.StatusBadRequest, "Format parameter salah", err.Error())
	}

	if isPrivate {
		token := f.Token
		if token == "" {
			token = c.Query("token")
		}
		if token == "" || token != salt {
			return res.Error(c, fiber.StatusForbidden, "Akses ditolak: token tidak valid atau tidak disertakan", nil)
		}
	}

	wlColumn := [...]string{"id", "event_id", "filename", "created_at"}
	f.SetDefaults("created_at", "desc")

	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := validate.Struct(f); err != nil {
		return res.Error(c, fiber.ErrBadRequest.Code, "Validasi parameter gagal", err.Error())
	}
	if !slices.Contains(wlColumn[:], f.OrderBy) {
		return res.Error(c, fiber.ErrBadRequest.Code, "Validasi parameter gagal", errors.New("Error:Field validation for 'OrderBy'. can't use column '"+f.OrderBy+"' as order by").Error())
	}

	list, meta, err := GetListPhoto(c.Context(), slug, &f.Pagination)

	if err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat melakukan query", err.Error())
	}

	return res.Success(c, "Berhasil mendapatkan data", list, &meta)
}

// AddPhoto adds a new photo to an event.
// @Summary Add a new photo
// @Description Add a new photo with its original URL and previews to an event by its slug.
// @Tags photos
// @Accept json
// @Produce json
// @Param request body photo.CreatePhotoReq true "Photo data"
// @Success 200 {object} response.JSONResponse "Successfully added photo"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Security CookieAuth
// @Router /photos [post]
func AddPhoto(c fiber.Ctx) error {
	reqBody := new(CreatePhotoReq)

	if err := c.Bind().JSON(reqBody); err != nil {
		return res.Error(c, fiber.StatusBadRequest, "Format body salah", err.Error())
	}

	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := validate.Struct(reqBody); err != nil {
		return res.Error(c, fiber.ErrBadRequest.Code, "Validasi data gagal", err.Error())
	}

	if err := CreatePhoto(c.Context(), reqBody); err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Gagal menambahkan foto", err.Error())
	}

	return res.Success(c, "Berhasil menambahkan foto", nil, nil)
}

// GetOriginalPhoto handles generating a temporary S3 presigned URL for an original photo.
// @Summary Get presigned URL for original photo
// @Description Get a 15-minute temporary presigned URL for the original photo using event slug and preview filename.
// @Tags photos
// @Accept json
// @Produce json
// @Param slug path string true "Event Slug"
// @Param preview path string true "Preview Filename"
// @Success 200 {object} response.JSONResponse "Successfully generated link"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 404 {object} response.JSONResponse "Photo not found"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Router /photos/{slug}/original/{preview} [get]
func GetOriginalPhoto(c fiber.Ctx) error {
	slug := c.Params("slug")
	preview := c.Params("preview")

	if slug == "" {
		return res.Error(c, fiber.StatusBadRequest, "Slug event tidak boleh kosong", nil)
	}
	if preview == "" {
		return res.Error(c, fiber.StatusBadRequest, "Preview tidak boleh kosong", nil)
	}

	if s3.S3Client == nil {
		return res.Error(c, fiber.StatusInternalServerError, "S3 client tidak terinisialisasi", nil)
	}

	photo, err := GetPhotoBySlugAndPreview(c.Context(), slug, preview)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res.Error(c, fiber.StatusNotFound, "Foto tidak ditemukan", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat mencari foto", err.Error())
	}

	objectName := fmt.Sprintf("originals/%s/%s", photo.EventSlug, photo.Filename)

	// Set content disposition to attachment to force browser download and set the filename
	reqParams := make(url.Values)
	reqParams.Set("response-content-disposition", fmt.Sprintf("attachment; filename=\"%s_%s\"", photo.EventSlug, photo.Filename))

	// Generate temporary S3 presigned URL (15 minutes validity)
	presignedURL, err := s3.S3Client.PresignedGetObject(c.Context(), s3.BucketName, objectName, 15*time.Minute, reqParams)
	if err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Gagal generate link S3", err.Error())
	}

	return res.Success(c, "Berhasil mendapatkan link foto original", fiber.Map{
		"url":      presignedURL.String(),
		"filename": fmt.Sprintf("%s_%s", photo.EventSlug, photo.Filename),
	}, nil)
}

