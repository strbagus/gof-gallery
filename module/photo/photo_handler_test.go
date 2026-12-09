package photo_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"github.com/strbagus/gof-gallery/internal/database"
	"github.com/strbagus/gof-gallery/module/photo"
)

func TestListPhotoPrivateTokenValidation(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()

	privateSlug := "test-photo-private-slug"
	publicSlug := "test-photo-public-slug"
	nonExistentSlug := "test-photo-non-existent-slug"
	expectedSalt := "photosalt123"

	// Cleanup any previous data
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.photos WHERE event_slug IN ($1, $2)", privateSlug, publicSlug)
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", privateSlug, publicSlug)

	// Create test events
	var privateEventID int
	err := database.PgxPool.QueryRow(ctx, `
		INSERT INTO public.events (name, slug, is_private, salt, created_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id
	`, "Private Photo Event", privateSlug, true, expectedSalt).Scan(&privateEventID)
	if err != nil {
		t.Fatalf("Failed to insert private test event: %v", err)
	}

	var publicEventID int
	err = database.PgxPool.QueryRow(ctx, `
		INSERT INTO public.events (name, slug, is_private, salt, created_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id
	`, "Public Photo Event", publicSlug, false, "anysalt").Scan(&publicEventID)
	if err != nil {
		t.Fatalf("Failed to insert public test event: %v", err)
	}

	// Insert test photos
	_, err = database.PgxPool.Exec(ctx, `
		INSERT INTO public.photos (event_id, event_slug, filename, preview, created_at)
		VALUES ($1, $2, $3, $4, now())
	`, privateEventID, privateSlug, "private_orig.jpg", "private_preview.jpg")
	if err != nil {
		t.Fatalf("Failed to insert photo for private event: %v", err)
	}

	_, err = database.PgxPool.Exec(ctx, `
		INSERT INTO public.photos (event_id, event_slug, filename, preview, created_at)
		VALUES ($1, $2, $3, $4, now())
	`, publicEventID, publicSlug, "public_orig.jpg", "public_preview.jpg")
	if err != nil {
		t.Fatalf("Failed to insert photo for public event: %v", err)
	}

	// Insert active, expired, and no-expiry access tokens for private event
	activeToken := "active-event-access-token-123"
	expiredToken := "expired-event-access-token-123"
	noExpiryToken := "no-expiry-event-access-token-123"
	_, err = database.PgxPool.Exec(ctx, `
		INSERT INTO public.event_access_tokens (token, event_id, expires_at)
		VALUES ($1, $2, now() + interval '1 day'), ($3, $2, now() - interval '1 day'), ($4, $2, NULL)
	`, activeToken, privateEventID, expiredToken, noExpiryToken)
	if err != nil {
		t.Fatalf("Failed to insert test access tokens: %v", err)
	}

	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.photos WHERE event_slug IN ($1, $2)", privateSlug, publicSlug)
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", privateSlug, publicSlug)
	}()

	app := fiber.New()
	photo.RegisterRoutes(app)

	// Case 1: Public event without token -> 200 OK
	reqPub := httptest.NewRequest("GET", "/photos/"+publicSlug, nil)
	respPub, err := app.Test(reqPub)
	if err != nil {
		t.Fatalf("Public event GET request failed: %v", err)
	}
	if respPub.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for public event photos, got %d", respPub.StatusCode)
	}

	// Case 2: Private event without token -> 403 Forbidden
	reqPrivNoToken := httptest.NewRequest("GET", "/photos/"+privateSlug, nil)
	respPrivNoToken, err := app.Test(reqPrivNoToken)
	if err != nil {
		t.Fatalf("Private event without token request failed: %v", err)
	}
	if respPrivNoToken.StatusCode != http.StatusForbidden {
		t.Errorf("Expected status 403 for private event photos without token, got %d", respPrivNoToken.StatusCode)
	}

	// Case 3: Private event with event salt (no longer accepted for guest access) -> 403 Forbidden
	reqPrivSaltToken := httptest.NewRequest("GET", "/photos/"+privateSlug+"?token="+expectedSalt, nil)
	respPrivSaltToken, err := app.Test(reqPrivSaltToken)
	if err != nil {
		t.Fatalf("Private event with salt token request failed: %v", err)
	}
	if respPrivSaltToken.StatusCode != http.StatusForbidden {
		t.Errorf("Expected status 403 for private event photos with salt token, got %d", respPrivSaltToken.StatusCode)
	}

	// Case 4: Private event with expired access token -> 403 Forbidden
	reqPrivExpiredToken := httptest.NewRequest("GET", "/photos/"+privateSlug+"?token="+expiredToken, nil)
	respPrivExpiredToken, err := app.Test(reqPrivExpiredToken)
	if err != nil {
		t.Fatalf("Private event with expired token request failed: %v", err)
	}
	if respPrivExpiredToken.StatusCode != http.StatusForbidden {
		t.Errorf("Expected status 403 for private event photos with expired token, got %d", respPrivExpiredToken.StatusCode)
	}

	// Case 5: Private event with active access token -> 200 OK
	reqPrivValidToken := httptest.NewRequest("GET", "/photos/"+privateSlug+"?token="+activeToken, nil)
	respPrivValidToken, err := app.Test(reqPrivValidToken)
	if err != nil {
		t.Fatalf("Private event with valid access token request failed: %v", err)
	}
	if respPrivValidToken.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for private event photos with valid access token, got %d", respPrivValidToken.StatusCode)
	}

	// Case 5b: Private event with no-expiry (expires_at IS NULL) access token -> 200 OK
	reqPrivNoExpiryToken := httptest.NewRequest("GET", "/photos/"+privateSlug+"?token="+noExpiryToken, nil)
	respPrivNoExpiryToken, err := app.Test(reqPrivNoExpiryToken)
	if err != nil {
		t.Fatalf("Private event with no-expiry access token request failed: %v", err)
	}
	if respPrivNoExpiryToken.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for private event photos with no-expiry access token, got %d", respPrivNoExpiryToken.StatusCode)
	}

	// Case 6: Non-existent event slug -> 404 Not Found
	reqNotFound := httptest.NewRequest("GET", "/photos/"+nonExistentSlug, nil)
	respNotFound, err := app.Test(reqNotFound)
	if err != nil {
		t.Fatalf("Non-existent event GET request failed: %v", err)
	}
	if respNotFound.StatusCode != http.StatusNotFound {
		t.Errorf("Expected status 404 for non-existent event, got %d", respNotFound.StatusCode)
	}

	// Case 7: Original photo on private event without token -> 403 Forbidden
	reqOrigNoToken := httptest.NewRequest("GET", "/photos/"+privateSlug+"/original/private_preview.jpg", nil)
	respOrigNoToken, err := app.Test(reqOrigNoToken)
	if err != nil {
		t.Fatalf("Private event original photo without token request failed: %v", err)
	}
	if respOrigNoToken.StatusCode != http.StatusForbidden {
		t.Errorf("Expected status 403 for private original photo without token, got %d", respOrigNoToken.StatusCode)
	}

	// Case 8: Admin photo endpoint on private event without guest token -> 200 OK (in dev bypass)
	reqAdminPriv := httptest.NewRequest("GET", "/photos/admin/"+privateSlug, nil)
	respAdminPriv, err := app.Test(reqAdminPriv)
	if err != nil {
		t.Fatalf("Admin private event GET request failed: %v", err)
	}
	if respAdminPriv.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for admin private event photos without guest token, got %d", respAdminPriv.StatusCode)
	}
}

func TestUploadPhotoValidation(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()
	slug := "test-upload-validation-slug"
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	_, err := database.PgxPool.Exec(ctx, `
		INSERT INTO public.events (name, slug, is_private, created_at)
		VALUES ($1, $2, false, now())
	`, "Upload Validation Event", slug)
	if err != nil {
		t.Fatalf("Failed to insert test event: %v", err)
	}

	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	}()

	app := fiber.New()
	photo.RegisterRoutes(app)

	// 1. Missing event_slug -> 400
	reqNoSlug := httptest.NewRequest("POST", "/photos/upload", nil)
	respNoSlug, err := app.Test(reqNoSlug)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	if respNoSlug.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected 400 for missing event_slug, got %d", respNoSlug.StatusCode)
	}

	// 2. Non-existent event -> 404
	var body2 bytes.Buffer
	w2 := multipart.NewWriter(&body2)
	_ = w2.WriteField("event_slug", "does-not-exist-event-slug")
	_ = w2.Close()
	req404 := httptest.NewRequest("POST", "/photos/upload", &body2)
	req404.Header.Set("Content-Type", w2.FormDataContentType())
	resp404, err := app.Test(req404)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	if resp404.StatusCode != http.StatusNotFound {
		t.Errorf("Expected 404 for non-existent event, got %d", resp404.StatusCode)
	}

	// 3. Unsupported extension (.txt) -> 400
	var body3 bytes.Buffer
	w3 := multipart.NewWriter(&body3)
	_ = w3.WriteField("event_slug", slug)
	part, _ := w3.CreateFormFile("file", "notes.txt")
	_, _ = part.Write([]byte("not an image"))
	_ = w3.Close()
	reqExt := httptest.NewRequest("POST", "/photos/upload", &body3)
	reqExt.Header.Set("Content-Type", w3.FormDataContentType())
	respExt, err := app.Test(reqExt)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	if respExt.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected 400 for unsupported file extension, got %d", respExt.StatusCode)
	}
}

func TestDeletePhoto(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()
	slug := "test-delete-photo-slug"
	preview := "delete_preview.webp"

	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.photos WHERE event_slug = $1", slug)
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)

	var eventID int
	err := database.PgxPool.QueryRow(ctx, `
		INSERT INTO public.events (name, slug, is_private, thumbnail, created_at)
		VALUES ($1, $2, false, $3, now())
		RETURNING id
	`, "Delete Photo Event", slug, preview).Scan(&eventID)
	if err != nil {
		t.Fatalf("Failed to insert test event: %v", err)
	}

	_, err = database.PgxPool.Exec(ctx, `
		INSERT INTO public.photos (event_id, event_slug, filename, preview, created_at)
		VALUES ($1, $2, $3, $4, now())
	`, eventID, slug, "delete_orig.jpg", preview)
	if err != nil {
		t.Fatalf("Failed to insert test photo: %v", err)
	}

	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.photos WHERE event_slug = $1", slug)
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	}()

	app := fiber.New()
	photo.RegisterRoutes(app)

	// Case 1: Delete existing photo -> 200 OK and clear matching thumbnail
	reqDel := httptest.NewRequest("DELETE", "/photos/"+slug+"/"+preview, nil)
	respDel, err := app.Test(reqDel)
	if err != nil {
		t.Fatalf("DELETE photo request failed: %v", err)
	}
	if respDel.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 when deleting photo, got %d", respDel.StatusCode)
	}

	var count int
	if err := database.PgxPool.QueryRow(ctx, "SELECT count(*) FROM public.photos WHERE event_slug = $1 AND preview = $2", slug, preview).Scan(&count); err != nil {
		t.Fatalf("Failed to verify photo deletion: %v", err)
	}
	if count != 0 {
		t.Errorf("Expected photo count 0 after delete, got %d", count)
	}

	var thumb *string
	if err := database.PgxPool.QueryRow(ctx, "SELECT thumbnail FROM public.events WHERE id = $1", eventID).Scan(&thumb); err != nil {
		t.Fatalf("Failed to verify event thumbnail reset: %v", err)
	}
	if thumb != nil {
		t.Errorf("Expected event thumbnail to be NULL after deleting thumbnail photo, got %q", *thumb)
	}

	// Case 2: Delete non-existent photo -> 404 Not Found
	reqNotFound := httptest.NewRequest("DELETE", "/photos/"+slug+"/nonexistent.webp", nil)
	respNotFound, err := app.Test(reqNotFound)
	if err != nil {
		t.Fatalf("DELETE non-existent photo request failed: %v", err)
	}
	if respNotFound.StatusCode != http.StatusNotFound {
		t.Errorf("Expected status 404 when deleting non-existent photo, got %d", respNotFound.StatusCode)
	}
}
