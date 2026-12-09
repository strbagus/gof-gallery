package photo

import (
	"errors"
	"fmt"
	"log"
	"mime"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/strbagus/gof-gallery/internal/s3"
	"github.com/strbagus/gof-gallery/module/event"
	res "github.com/strbagus/gof-gallery/pkg/response"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

func authorizeEventPhotos(c fiber.Ctx, slug, token string) (bool, error) {
	isPrivate, allowed, err := event.VerifyEventAccess(c.Context(), slug, token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, res.Error(c, fiber.StatusNotFound, "Event tidak ditemukan", err.Error())
		}
		return false, res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat memeriksa event", err.Error())
	}

	if isPrivate && !allowed {
		return false, res.Error(c, fiber.StatusForbidden, "Akses ditolak: token tidak valid, kedaluwarsa, atau tidak disertakan", nil)
	}
	return true, nil
}

func listEventPhotos(c fiber.Ctx, slug string, f *ListPhotoRequest) error {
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

// AdminListPhoto handles listing photos for any event (including private) for authenticated admins.
// @Summary List photos by event slug (Admin)
// @Description Get a paginated list of photos associated with an event slug without requiring a guest access token.
// @Tags photos
// @Accept json
// @Produce json
// @Param slug path string true "Event Slug"
// @Param page query int false "Page number" default(1)
// @Param limit query int false "Number of items per page" default(10)
// @Success 200 {object} response.JSONResponse{data=[]photo.Photo,metadata=response.Metadata} "Successfully retrieved photos"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 404 {object} response.JSONResponse "Event not found"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Security CookieAuth
// @Router /photos/admin/{slug} [get]
func AdminListPhoto(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return res.Error(c, fiber.StatusBadRequest, "Slug event tidak boleh kosong", nil)
	}

	if _, _, err := event.GetEventSaltBySlug(c.Context(), slug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res.Error(c, fiber.StatusNotFound, "Event tidak ditemukan", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat memeriksa event", err.Error())
	}

	f := new(ListPhotoRequest)
	if err := c.Bind().Query(f); err != nil {
		return res.Error(c, fiber.StatusBadRequest, "Format parameter salah", err.Error())
	}

	return listEventPhotos(c, slug, f)
}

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

	f := new(ListPhotoRequest)

	if err := c.Bind().Query(f); err != nil {
		return res.Error(c, fiber.StatusBadRequest, "Format parameter salah", err.Error())
	}

	token := f.Token
	if token == "" {
		token = c.Query("token")
	}
	if ok, err := authorizeEventPhotos(c, slug, token); !ok {
		return err
	}

	return listEventPhotos(c, slug, f)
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

var allowedImageExts = []string{".jpg", ".jpeg", ".png", ".webp", ".heic", ".heif", ".tif", ".tiff"}

// UploadPhoto handles multipart image upload, WebP preview generation via vips, S3 upload, and DB registration.
// @Summary Upload and process a photo
// @Description Upload an original image, generate lg (1600px), md (400px), and sm (20px) WebP previews using vips, upload all to S3, and save metadata.
// @Tags photos
// @Accept multipart/form-data
// @Produce json
// @Param event_slug formData string true "Event Slug"
// @Param file formData file true "Image file"
// @Success 200 {object} response.JSONResponse "Successfully uploaded photo"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 404 {object} response.JSONResponse "Event not found"
// @Failure 409 {object} response.JSONResponse "Duplicate photo filename"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Security CookieAuth
// @Router /photos/upload [post]
func UploadPhoto(c fiber.Ctx) error {
	eventSlug := strings.TrimSpace(c.FormValue("event_slug"))
	if eventSlug == "" {
		return res.Error(c, fiber.StatusBadRequest, "Slug event tidak boleh kosong", nil)
	}

	if _, _, err := event.GetEventSaltBySlug(c.Context(), eventSlug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res.Error(c, fiber.StatusNotFound, "Event tidak ditemukan", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Terjadi kesalahan saat memeriksa event", err.Error())
	}

	fileHeader, err := c.FormFile("file")
	if err != nil || fileHeader == nil {
		return res.Error(c, fiber.StatusBadRequest, "File foto wajib diunggah", nil)
	}

	filename := filepath.Base(strings.TrimSpace(fileHeader.Filename))
	ext := strings.ToLower(filepath.Ext(filename))
	if filename == "" || filename == "." || !slices.Contains(allowedImageExts, ext) {
		return res.Error(c, fiber.StatusBadRequest, "Format file tidak didukung (gunakan jpg, jpeg, png, webp, heic, atau tiff)", nil)
	}

	if s3.S3Client == nil {
		return res.Error(c, fiber.StatusInternalServerError, "S3 client tidak terinisialisasi", nil)
	}

	baseName := strings.TrimSuffix(filename, filepath.Ext(filename))
	if baseName == "" {
		return res.Error(c, fiber.StatusBadRequest, "Nama file tidak valid", nil)
	}
	previewName := baseName + ".webp"

	tmpDir, err := os.MkdirTemp("", "photo-upload-*")
	if err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Gagal membuat direktori sementara", err.Error())
	}
	defer os.RemoveAll(tmpDir)

	srcPath := filepath.Join(tmpDir, filename)
	if err := c.SaveFile(fileHeader, srcPath); err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Gagal menyimpan file sementara", err.Error())
	}

	origContentType := mime.TypeByExtension(ext)
	if origContentType == "" {
		origContentType = "application/octet-stream"
	}

	origObject := fmt.Sprintf("originals/%s/%s", eventSlug, filename)
	if err := s3.UploadFile(c.Context(), origObject, srcPath, origContentType); err != nil {
		return res.Error(c, fiber.StatusInternalServerError, "Gagal mengupload file original ke S3", err.Error())
	}

	variants := []struct {
		prefix string
		width  string
	}{
		{prefix: "lg_", width: "1600"},
		{prefix: "md_", width: "400"},
		{prefix: "sm_", width: "20"},
	}

	for _, v := range variants {
		dstName := v.prefix + previewName
		dstPath := filepath.Join(tmpDir, dstName)
		cmd := exec.CommandContext(c.Context(), "vips", "thumbnail", srcPath, dstPath, v.width)
		if out, err := cmd.CombinedOutput(); err != nil {
			return res.Error(c, fiber.StatusInternalServerError, fmt.Sprintf("Gagal memproses thumbnail %s", v.prefix), string(out))
		}
		previewObject := fmt.Sprintf("previews/%s/%s", eventSlug, dstName)
		if err := s3.UploadFile(c.Context(), previewObject, dstPath, "image/webp"); err != nil {
			return res.Error(c, fiber.StatusInternalServerError, fmt.Sprintf("Gagal mengupload preview %s ke S3", v.prefix), err.Error())
		}
	}

	if err := CreatePhoto(c.Context(), &CreatePhotoReq{
		EventSlug: eventSlug,
		Filename:  filename,
		Preview:   previewName,
	}); err != nil {
		if strings.Contains(err.Error(), "23505") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return res.Error(c, fiber.StatusConflict, "Foto dengan nama file ini sudah ada di event", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Gagal menyimpan metadata foto", err.Error())
	}

	return res.Success(c, "Berhasil mengupload foto", fiber.Map{
		"filename": filename,
		"preview":  previewName,
	}, nil)
}

// GetOriginalPhoto handles generating a temporary S3 presigned URL for an original photo.
// @Summary Get presigned URL for original photo
// @Description Get a 15-minute temporary presigned URL for the original photo using event slug and preview filename.
// @Tags photos
// @Accept json
// @Produce json
// @Param slug path string true "Event Slug"
// @Param preview path string true "Preview Filename"
// @Param token query string false "Access token for private events"
// @Success 200 {object} response.JSONResponse "Successfully generated link"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 403 {object} response.JSONResponse "Forbidden"
// @Failure 404 {object} response.JSONResponse "Photo or event not found"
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

	if ok, err := authorizeEventPhotos(c, slug, c.Query("token")); !ok {
		return err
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

// DeletePhoto removes a photo from the database, clears matching event thumbnail, and deletes its S3 objects.
// @Summary Delete a photo
// @Description Delete a photo by event slug and preview filename, clearing event thumbnail if matched and removing S3 original/preview objects.
// @Tags photos
// @Accept json
// @Produce json
// @Param slug path string true "Event Slug"
// @Param preview path string true "Preview Filename"
// @Success 200 {object} response.JSONResponse "Successfully deleted photo"
// @Failure 400 {object} response.JSONResponse "Bad request"
// @Failure 404 {object} response.JSONResponse "Photo not found"
// @Failure 500 {object} response.JSONResponse "Internal server error"
// @Security CookieAuth
// @Router /photos/{slug}/{preview} [delete]
func DeletePhoto(c fiber.Ctx) error {
	slug := c.Params("slug")
	preview := c.Params("preview")

	if slug == "" {
		return res.Error(c, fiber.StatusBadRequest, "Slug event tidak boleh kosong", nil)
	}
	if preview == "" {
		return res.Error(c, fiber.StatusBadRequest, "Preview tidak boleh kosong", nil)
	}

	deleted, err := DeletePhotoBySlugAndPreview(c.Context(), slug, preview)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return res.Error(c, fiber.StatusNotFound, "Foto tidak ditemukan", err.Error())
		}
		return res.Error(c, fiber.StatusInternalServerError, "Gagal menghapus foto", err.Error())
	}

	if s3.S3Client != nil {
		objects := []string{
			fmt.Sprintf("originals/%s/%s", deleted.EventSlug, deleted.Filename),
			fmt.Sprintf("previews/%s/lg_%s", deleted.EventSlug, deleted.Preview),
			fmt.Sprintf("previews/%s/md_%s", deleted.EventSlug, deleted.Preview),
			fmt.Sprintf("previews/%s/sm_%s", deleted.EventSlug, deleted.Preview),
		}
		for _, obj := range objects {
			if err := s3.DeleteFile(c.Context(), obj); err != nil {
				log.Printf("Peringatan: gagal menghapus objek S3 %s: %v", obj, err)
			}
		}
	}

	return res.Success(c, "Berhasil menghapus foto", nil, nil)
}

