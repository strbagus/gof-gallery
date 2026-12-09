package event_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"github.com/strbagus/gof-gallery/internal/database"
	"github.com/strbagus/gof-gallery/module/event"
	res "github.com/strbagus/gof-gallery/pkg/response"
)

func TestEventTokensEndpoints(t *testing.T) {
	// Load environment variables
	_ = godotenv.Load("../../.env")

	// Set APP_ENV to development to bypass AdminMiddleware
	os.Setenv("APP_ENV", "development")

	// Initialize Postgres
	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()

	// Clean up any pre-existing test data
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", "test-event-token-slug")

	// 1. Create a test event
	createReq := &event.CreateRequest{
		Event: event.Event{
			Name:      "Test Event for Tokens",
			Slug:      "test-event-token-slug",
			IsPrivate: true,
		},
	}
	err := event.CreateEvent(ctx, createReq)
	if err != nil {
		t.Fatalf("Failed to create test event: %v", err)
	}
	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", "test-event-token-slug")
	}()

	// Retrieve event detail to get ID
	evt, err := event.GetEventBySlug(ctx, "test-event-token-slug")
	if err != nil {
		t.Fatalf("Failed to retrieve test event: %v", err)
	}
	_ = evt

	// 2. Setup Fiber application
	app := fiber.New()
	event.RegisterRoutes(app)

	// --- Endpoint 1: POST /events/:slug/tokens ---
	payload := map[string]any{
		"duration_days": 10,
	}
	payloadBytes, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/events/test-event-token-slug/tokens", bytes.NewReader(payloadBytes))
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("POST request failed: %v", err)
	}

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", resp.StatusCode)
	}

	var postResponse res.JSONResponse
	if err := json.NewDecoder(resp.Body).Decode(&postResponse); err != nil {
		t.Fatalf("Failed to decode POST response: %v", err)
	}

	if postResponse.Status != "success" {
		t.Errorf("Expected status 'success', got '%s'", postResponse.Status)
	}

	// Extract generated token
	dataMap, ok := postResponse.Data.(map[string]any)
	if !ok {
		t.Fatalf("Expected Data to be map[string]any, got %T", postResponse.Data)
	}

	tokenStr, _ := dataMap["token"].(string)
	if len(tokenStr) != 64 {
		t.Errorf("Expected token length 64, got %d", len(tokenStr))
	}

	// --- Endpoint 2: GET /events/:slug/tokens ---
	reqGet := httptest.NewRequest("GET", "/events/test-event-token-slug/tokens", nil)
	respGet, err := app.Test(reqGet)
	if err != nil {
		t.Fatalf("GET request failed: %v", err)
	}

	if respGet.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", respGet.StatusCode)
	}

	var getResponse res.JSONResponse
	if err := json.NewDecoder(respGet.Body).Decode(&getResponse); err != nil {
		t.Fatalf("Failed to decode GET response: %v", err)
	}

	tokensList, ok := getResponse.Data.([]any)
	if !ok || len(tokensList) == 0 {
		t.Fatalf("Expected non-empty list of tokens, got: %v", getResponse.Data)
	}

	// --- Endpoint 3: DELETE /events/:slug/tokens/:token ---
	reqDelete := httptest.NewRequest("DELETE", "/events/test-event-token-slug/tokens/"+tokenStr, nil)
	respDelete, err := app.Test(reqDelete)
	if err != nil {
		t.Fatalf("DELETE request failed: %v", err)
	}

	if respDelete.StatusCode != http.StatusNoContent {
		t.Errorf("Expected status 204, got %d", respDelete.StatusCode)
	}

	// Verify token is deleted
	reqGetAfter := httptest.NewRequest("GET", "/events/test-event-token-slug/tokens", nil)
	respGetAfter, err := app.Test(reqGetAfter)
	if err != nil {
		t.Fatalf("GET after DELETE request failed: %v", err)
	}

	var getResponseAfter res.JSONResponse
	_ = json.NewDecoder(respGetAfter.Body).Decode(&getResponseAfter)
	tokensListAfter, _ := getResponseAfter.Data.([]any)
	if len(tokensListAfter) != 0 {
		t.Errorf("Expected token list to be empty after delete, got %d items", len(tokensListAfter))
	}

	// --- Endpoint 1b: POST /events/:slug/tokens with duration: "no_expiry" ---
	noExpiryBytes, _ := json.Marshal(map[string]any{"duration": "no_expiry"})
	reqNoExpiry := httptest.NewRequest("POST", "/events/test-event-token-slug/tokens", bytes.NewReader(noExpiryBytes))
	reqNoExpiry.Header.Set("Content-Type", "application/json")
	respNoExpiry, err := app.Test(reqNoExpiry)
	if err != nil {
		t.Fatalf("POST no_expiry request failed: %v", err)
	}
	if respNoExpiry.StatusCode != http.StatusCreated {
		t.Fatalf("Expected status 201 for no_expiry, got %d", respNoExpiry.StatusCode)
	}
	var noExpiryResp res.JSONResponse
	if err := json.NewDecoder(respNoExpiry.Body).Decode(&noExpiryResp); err != nil {
		t.Fatalf("Failed to decode no_expiry response: %v", err)
	}
	noExpiryData, ok := noExpiryResp.Data.(map[string]any)
	if !ok {
		t.Fatalf("Expected Data map for no_expiry, got %T", noExpiryResp.Data)
	}
	if noExpiryData["expires_at"] != nil {
		t.Errorf("Expected expires_at to be nil for no_expiry, got %v", noExpiryData["expires_at"])
	}
	noExpiryToken, _ := noExpiryData["token"].(string)

	// Verify no_expiry token appears in GET /events/:slug/tokens
	reqGetNoExpiry := httptest.NewRequest("GET", "/events/test-event-token-slug/tokens", nil)
	respGetNoExpiry, err := app.Test(reqGetNoExpiry)
	if err != nil {
		t.Fatalf("GET tokens for no_expiry failed: %v", err)
	}
	if respGetNoExpiry.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respGetNoExpiry.StatusCode)
	}
	var getNoExpiryResp res.JSONResponse
	_ = json.NewDecoder(respGetNoExpiry.Body).Decode(&getNoExpiryResp)
	noExpiryList, _ := getNoExpiryResp.Data.([]any)
	foundNoExpiry := false
	for _, item := range noExpiryList {
		if m, ok := item.(map[string]any); ok && m["token"] == noExpiryToken {
			foundNoExpiry = true
			if m["expires_at"] != nil {
				t.Errorf("Expected listed no_expiry token to have nil expires_at, got %v", m["expires_at"])
			}
		}
	}
	if !foundNoExpiry {
		t.Errorf("Expected no_expiry token %s in GET /events/:slug/tokens", noExpiryToken)
	}

	// --- Endpoint 1c: POST /events/:slug/tokens with duration: "3m" ---
	threeMonthsBytes, _ := json.Marshal(map[string]any{"duration": "3m"})
	reqThreeMonths := httptest.NewRequest("POST", "/events/test-event-token-slug/tokens", bytes.NewReader(threeMonthsBytes))
	reqThreeMonths.Header.Set("Content-Type", "application/json")
	respThreeMonths, err := app.Test(reqThreeMonths)
	if err != nil {
		t.Fatalf("POST 3m request failed: %v", err)
	}
	if respThreeMonths.StatusCode != http.StatusCreated {
		t.Fatalf("Expected status 201 for 3m, got %d", respThreeMonths.StatusCode)
	}
	var threeMonthsResp res.JSONResponse
	_ = json.NewDecoder(respThreeMonths.Body).Decode(&threeMonthsResp)
	threeMonthsData, _ := threeMonthsResp.Data.(map[string]any)
	if threeMonthsData["expires_at"] == nil {
		t.Errorf("Expected non-nil expires_at for 3m")
	}

	// --- Endpoint 1d: POST /events/:slug/tokens with empty payload -> 400 ---
	reqEmpty := httptest.NewRequest("POST", "/events/test-event-token-slug/tokens", bytes.NewReader([]byte(`{}`)))
	reqEmpty.Header.Set("Content-Type", "application/json")
	respEmpty, err := app.Test(reqEmpty)
	if err != nil {
		t.Fatalf("POST empty payload request failed: %v", err)
	}
	if respEmpty.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected status 400 for empty payload, got %d", respEmpty.StatusCode)
	}

	// --- Endpoint 4: PUT /events/:slug ---
	updatePayload := map[string]any{
		"name":       "Updated Event Name",
		"slug":       "test-event-token-slug-updated",
		"location":   "Updated Location",
		"is_private": false,
	}
	updateBytes, _ := json.Marshal(updatePayload)
	reqUpdate := httptest.NewRequest("PUT", "/events/test-event-token-slug", bytes.NewReader(updateBytes))
	reqUpdate.Header.Set("Content-Type", "application/json")
	respUpdate, err := app.Test(reqUpdate)
	if err != nil {
		t.Fatalf("PUT request failed: %v", err)
	}
	if respUpdate.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", respUpdate.StatusCode)
	}

	// Verify updated event details
	updatedEvt, err := event.GetEventBySlug(ctx, "test-event-token-slug-updated")
	if err != nil {
		t.Fatalf("Failed to retrieve updated event: %v", err)
	}
	if updatedEvt.Name != "Updated Event Name" {
		t.Errorf("Expected name 'Updated Event Name', got '%s'", updatedEvt.Name)
	}

	// Clean up using the updated slug later
	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", "test-event-token-slug-updated")
	}()

	// --- Endpoint 5: DELETE /events/:slug ---
	reqDeleteEvt := httptest.NewRequest("DELETE", "/events/test-event-token-slug-updated", nil)
	respDeleteEvt, err := app.Test(reqDeleteEvt)
	if err != nil {
		t.Fatalf("DELETE event request failed: %v", err)
	}
	if respDeleteEvt.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", respDeleteEvt.StatusCode)
	}

	// Verify it is soft deleted (deleted_at is set, GetEventBySlug returns ErrNoRows)
	_, err = event.GetEventBySlug(ctx, "test-event-token-slug-updated")
	if err == nil {
		t.Errorf("Expected event to be soft-deleted and not found, but it was found")
	}
}

func TestGetEventDetailPrivateTokenValidation(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()

	privateSlug := "test-private-event-slug"
	publicSlug := "test-public-event-slug"
	expectedSalt := "secretsalt123"

	// Cleanup any previous data
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", privateSlug, publicSlug)

	// Create test events
	_, err := database.PgxPool.Exec(ctx, `
		INSERT INTO public.events (name, slug, is_private, salt, created_at)
		VALUES ($1, $2, $3, $4, now())
	`, "Private Event Test", privateSlug, true, expectedSalt)
	if err != nil {
		t.Fatalf("Failed to insert private test event: %v", err)
	}

	_, err = database.PgxPool.Exec(ctx, `
		INSERT INTO public.events (name, slug, is_private, salt, created_at)
		VALUES ($1, $2, $3, $4, now())
	`, "Public Event Test", publicSlug, false, "anysalt")
	if err != nil {
		t.Fatalf("Failed to insert public test event: %v", err)
	}

	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", privateSlug, publicSlug)
	}()

	app := fiber.New()
	event.RegisterRoutes(app)

	// Case 1: Public event without token -> 200 OK
	reqPub := httptest.NewRequest("GET", "/events/"+publicSlug, nil)
	respPub, err := app.Test(reqPub)
	if err != nil {
		t.Fatalf("Public event GET request failed: %v", err)
	}
	if respPub.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for public event, got %d", respPub.StatusCode)
	}

	// Case 2: Private event without token -> 200 OK (public-safe event info only, photos remain token-gated)
	reqPrivNoToken := httptest.NewRequest("GET", "/events/"+privateSlug, nil)
	respPrivNoToken, err := app.Test(reqPrivNoToken)
	if err != nil {
		t.Fatalf("Private event without token request failed: %v", err)
	}
	if respPrivNoToken.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for private event info without token, got %d", respPrivNoToken.StatusCode)
	}

	// Case 3: Private event with token -> 200 OK
	reqPrivCorrectToken := httptest.NewRequest("GET", "/events/"+privateSlug+"?token="+expectedSalt, nil)
	respPrivCorrectToken, err := app.Test(reqPrivCorrectToken)
	if err != nil {
		t.Fatalf("Private event with valid token request failed: %v", err)
	}
	if respPrivCorrectToken.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for private event with correct token, got %d", respPrivCorrectToken.StatusCode)
	}

	// Verify that EventDetailResponse does not expose salt in JSON
	var detailResp res.JSONResponse
	if err := json.NewDecoder(respPrivCorrectToken.Body).Decode(&detailResp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	dataMap, ok := detailResp.Data.(map[string]any)
	if !ok {
		t.Fatalf("Expected Data to be map[string]any, got %T", detailResp.Data)
	}
	if _, hasSalt := dataMap["salt"]; hasSalt {
		t.Errorf("Expected EventDetailResponse to not contain 'salt', but it was found")
	}
}

func TestListEventWithSalt(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()

	slug1 := "test-with-salt-1"
	slug2 := "test-with-salt-2"
	salt1 := "salt-value-1"
	salt2 := "salt-value-2"

	// Cleanup
	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", slug1, slug2)

	_, err := database.PgxPool.Exec(ctx, `
		INSERT INTO public.events (name, slug, is_private, salt, created_at)
		VALUES ($1, $2, $3, $4, now()), ($5, $6, $7, $8, now())
	`, "Salt Event 1", slug1, true, salt1, "Salt Event 2", slug2, false, salt2)
	if err != nil {
		t.Fatalf("Failed to insert test events: %v", err)
	}

	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", slug1, slug2)
	}()

	app := fiber.New()
	event.RegisterRoutes(app)

	// 1. Protected endpoint /events/with-salt should return salt
	reqProtected := httptest.NewRequest("GET", "/events/with-salt?search=test-with-salt-1", nil)
	respProtected, err := app.Test(reqProtected)
	if err != nil {
		t.Fatalf("GET /events/with-salt failed: %v", err)
	}
	if respProtected.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", respProtected.StatusCode)
	}

	var protectedJSON res.JSONResponse
	if err := json.NewDecoder(respProtected.Body).Decode(&protectedJSON); err != nil {
		t.Fatalf("Failed to decode /events/with-salt response: %v", err)
	}

	items, ok := protectedJSON.Data.([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("Expected non-empty list of events from /events/with-salt, got %v", protectedJSON.Data)
	}
	firstItem := items[0].(map[string]any)
	if saltVal, exists := firstItem["salt"]; !exists || saltVal != salt1 {
		t.Errorf("Expected salt '%s' in /events/with-salt, got '%v'", salt1, saltVal)
	}

	// 2. Public endpoint /events should NOT return salt
	reqPublic := httptest.NewRequest("GET", "/events?search=test-with-salt-1", nil)
	respPublic, err := app.Test(reqPublic)
	if err != nil {
		t.Fatalf("GET /events failed: %v", err)
	}
	if respPublic.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", respPublic.StatusCode)
	}

	var publicJSON res.JSONResponse
	if err := json.NewDecoder(respPublic.Body).Decode(&publicJSON); err != nil {
		t.Fatalf("Failed to decode /events response: %v", err)
	}

	publicItems, ok := publicJSON.Data.([]any)
	if !ok || len(publicItems) == 0 {
		t.Fatalf("Expected non-empty list of events from /events, got %v", publicJSON.Data)
	}
	firstPublicItem := publicItems[0].(map[string]any)
	if _, exists := firstPublicItem["salt"]; exists {
		t.Errorf("Expected no salt in public /events response, but found salt")
	}
}

func TestEventTags(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()

	slugDefault := "test-tags-default"
	slugTagged := "test-tags-tagged"

	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", slugDefault, slugTagged)
	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug IN ($1, $2)", slugDefault, slugTagged)
	}()

	app := fiber.New()
	event.RegisterRoutes(app)

	// 1. POST /events without tags -> defaults to empty slice []
	createDefaultPayload, _ := json.Marshal(map[string]any{
		"name":       "Default Tags Event",
		"slug":       slugDefault,
		"is_private": false,
	})
	reqCreateDefault := httptest.NewRequest("POST", "/events", bytes.NewReader(createDefaultPayload))
	reqCreateDefault.Header.Set("Content-Type", "application/json")
	respCreateDefault, err := app.Test(reqCreateDefault)
	if err != nil {
		t.Fatalf("POST /events (default tags) failed: %v", err)
	}
	if respCreateDefault.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respCreateDefault.StatusCode)
	}

	// Verify detail response has tags: [] (not null)
	respDetailDefault, err := app.Test(httptest.NewRequest("GET", "/events/"+slugDefault, nil))
	if err != nil {
		t.Fatalf("GET /events/%s failed: %v", slugDefault, err)
	}
	var detailDefaultJSON res.JSONResponse
	if err := json.NewDecoder(respDetailDefault.Body).Decode(&detailDefaultJSON); err != nil {
		t.Fatalf("Failed to decode detail response: %v", err)
	}
	detailDefaultMap := detailDefaultJSON.Data.(map[string]any)
	defaultTags, exists := detailDefaultMap["tags"].([]any)
	if !exists || len(defaultTags) != 0 {
		t.Errorf("Expected tags to be empty array [], got %#v", detailDefaultMap["tags"])
	}

	// 2. POST /events with invalid empty/whitespace tag -> 400 Bad Request
	invalidPayload, _ := json.Marshal(map[string]any{
		"name":       "Invalid Tag Event",
		"slug":       "test-tags-invalid",
		"is_private": false,
		"tags":       []string{"   "},
	})
	reqInvalid := httptest.NewRequest("POST", "/events", bytes.NewReader(invalidPayload))
	reqInvalid.Header.Set("Content-Type", "application/json")
	respInvalid, err := app.Test(reqInvalid)
	if err != nil {
		t.Fatalf("POST /events (invalid tags) failed: %v", err)
	}
	if respInvalid.StatusCode != http.StatusBadRequest {
		t.Errorf("Expected status 400 for whitespace tag, got %d", respInvalid.StatusCode)
	}

	// 3. POST /events with tags (trimmed and deduplicated)
	createTaggedPayload, _ := json.Marshal(map[string]any{
		"name":       "Tagged Event",
		"slug":       slugTagged,
		"is_private": false,
		"tags":       []string{"wedding", " outdoor ", "wedding"},
	})
	reqCreateTagged := httptest.NewRequest("POST", "/events", bytes.NewReader(createTaggedPayload))
	reqCreateTagged.Header.Set("Content-Type", "application/json")
	respCreateTagged, err := app.Test(reqCreateTagged)
	if err != nil {
		t.Fatalf("POST /events (with tags) failed: %v", err)
	}
	if respCreateTagged.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respCreateTagged.StatusCode)
	}

	// Verify GET /events/:slug returns ["wedding", "outdoor"]
	evtDetail, err := event.GetEventBySlug(ctx, slugTagged)
	if err != nil {
		t.Fatalf("GetEventBySlug failed: %v", err)
	}
	if !reflect.DeepEqual(evtDetail.Tags, []string{"wedding", "outdoor"}) {
		t.Errorf("Expected tags [wedding outdoor], got %v", evtDetail.Tags)
	}

	// 4. Filter GET /events?tag=outdoor -> returns only slugTagged
	respFiltered, err := app.Test(httptest.NewRequest("GET", "/events?tag=outdoor", nil))
	if err != nil {
		t.Fatalf("GET /events?tag=outdoor failed: %v", err)
	}
	if respFiltered.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respFiltered.StatusCode)
	}
	var filteredJSON res.JSONResponse
	if err := json.NewDecoder(respFiltered.Body).Decode(&filteredJSON); err != nil {
		t.Fatalf("Failed to decode filtered /events response: %v", err)
	}
	filteredItems := filteredJSON.Data.([]any)
	foundTagged := false
	for _, raw := range filteredItems {
		m := raw.(map[string]any)
		if m["slug"] == slugDefault {
			t.Errorf("Did not expect %s in tag=outdoor filtered results", slugDefault)
		}
		if m["slug"] == slugTagged {
			foundTagged = true
			if !reflect.DeepEqual(m["tags"], []any{"wedding", "outdoor"}) {
				t.Errorf("Expected tags [wedding outdoor] in list item, got %v", m["tags"])
			}
		}
	}
	if !foundTagged {
		t.Errorf("Expected %s in tag=outdoor filtered results", slugTagged)
	}

	// 5. Filter GET /events/with-salt?tag=wedding -> returns slugTagged with tags
	respWithSalt, err := app.Test(httptest.NewRequest("GET", "/events/with-salt?tag=wedding", nil))
	if err != nil {
		t.Fatalf("GET /events/with-salt?tag=wedding failed: %v", err)
	}
	if respWithSalt.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respWithSalt.StatusCode)
	}

	// 6. PUT /events/:slug updates tags
	updatePayload, _ := json.Marshal(map[string]any{
		"name":       "Tagged Event Updated",
		"slug":       slugTagged,
		"is_private": false,
		"tags":       []string{"portrait", "studio"},
	})
	reqUpdate := httptest.NewRequest("PUT", "/events/"+slugTagged, bytes.NewReader(updatePayload))
	reqUpdate.Header.Set("Content-Type", "application/json")
	respUpdate, err := app.Test(reqUpdate)
	if err != nil {
		t.Fatalf("PUT /events/%s failed: %v", slugTagged, err)
	}
	if respUpdate.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respUpdate.StatusCode)
	}

	evtUpdated, err := event.GetEventBySlug(ctx, slugTagged)
	if err != nil {
		t.Fatalf("GetEventBySlug after update failed: %v", err)
	}
	if !reflect.DeepEqual(evtUpdated.Tags, []string{"portrait", "studio"}) {
		t.Errorf("Expected updated tags [portrait studio], got %v", evtUpdated.Tags)
	}
}

func TestSetEventThumbnail(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()
	slug := "test-event-thumbnail-slug"

	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	}()

	err := event.CreateEvent(ctx, &event.CreateRequest{
		Event: event.Event{
			Name: "Thumbnail Test Event",
			Slug: slug,
		},
	})
	if err != nil {
		t.Fatalf("Failed to create test event: %v", err)
	}

	evt, err := event.GetEventBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetEventBySlug failed: %v", err)
	}

	_, err = database.PgxPool.Exec(ctx, `
		insert into public.photos (event_id, event_slug, filename, preview, created_at)
		values
			($1, $2, 'photo1.jpg', 'photo1.webp', now() - interval '2 minutes'),
			($1, $2, 'photo2.jpg', 'photo2.webp', now() - interval '1 minute')
	`, evt.ID, slug)
	if err != nil {
		t.Fatalf("Failed to insert test photos: %v", err)
	}

	app := fiber.New()
	event.RegisterRoutes(app)

	// 1. Default thumbnail falls back to oldest photo (photo1.webp)
	evtBefore, err := event.GetEventBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetEventBySlug before patch failed: %v", err)
	}
	if evtBefore.Thumbnail == nil || *evtBefore.Thumbnail != "photo1.webp" {
		t.Fatalf("Expected fallback thumbnail photo1.webp, got %v", evtBefore.Thumbnail)
	}

	// 2. PATCH with non-existent photo returns 404
	badBody, _ := json.Marshal(map[string]string{"thumbnail": "does-not-exist.webp"})
	badReq := httptest.NewRequest("PATCH", "/events/"+slug+"/thumbnail", bytes.NewReader(badBody))
	badReq.Header.Set("Content-Type", "application/json")
	badResp, err := app.Test(badReq)
	if err != nil {
		t.Fatalf("PATCH with unknown photo failed: %v", err)
	}
	if badResp.StatusCode != http.StatusNotFound {
		t.Errorf("Expected 404 for unknown photo, got %d", badResp.StatusCode)
	}

	// 3. PATCH with valid photo2.webp updates thumbnail
	okBody, _ := json.Marshal(map[string]string{"thumbnail": "photo2.webp"})
	okReq := httptest.NewRequest("PATCH", "/events/"+slug+"/thumbnail", bytes.NewReader(okBody))
	okReq.Header.Set("Content-Type", "application/json")
	okResp, err := app.Test(okReq)
	if err != nil {
		t.Fatalf("PATCH /events/%s/thumbnail failed: %v", slug, err)
	}
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("Expected 200, got %d", okResp.StatusCode)
	}

	evtAfter, err := event.GetEventBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetEventBySlug after patch failed: %v", err)
	}
	if evtAfter.Thumbnail == nil || *evtAfter.Thumbnail != "photo2.webp" {
		t.Errorf("Expected updated thumbnail photo2.webp, got %v", evtAfter.Thumbnail)
	}
}

func TestEventCameraField(t *testing.T) {
	_ = godotenv.Load("../../.env")
	os.Setenv("APP_ENV", "development")

	database.InitPostgres()
	defer database.ClosePostgres()

	ctx := context.Background()
	slug := "test-event-camera-slug"

	_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	defer func() {
		_, _ = database.PgxPool.Exec(ctx, "DELETE FROM public.events WHERE slug = $1", slug)
	}()

	app := fiber.New()
	event.RegisterRoutes(app)

	createPayload, _ := json.Marshal(map[string]any{
		"name":   "Camera Test Event",
		"slug":   slug,
		"camera": "  Fujifilm X-T5  ",
	})
	reqCreate := httptest.NewRequest("POST", "/events", bytes.NewReader(createPayload))
	reqCreate.Header.Set("Content-Type", "application/json")
	respCreate, err := app.Test(reqCreate)
	if err != nil {
		t.Fatalf("POST /events failed: %v", err)
	}
	if respCreate.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respCreate.StatusCode)
	}

	evt, err := event.GetEventBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetEventBySlug failed: %v", err)
	}
	if evt.Camera == nil || *evt.Camera != "Fujifilm X-T5" {
		t.Errorf("Expected trimmed camera 'Fujifilm X-T5', got %v", evt.Camera)
	}

	// Clearing camera to empty string stores nil
	updatePayload, _ := json.Marshal(map[string]any{
		"name":   "Camera Test Event",
		"slug":   slug,
		"camera": "   ",
	})
	reqUpdate := httptest.NewRequest("PUT", "/events/"+slug, bytes.NewReader(updatePayload))
	reqUpdate.Header.Set("Content-Type", "application/json")
	respUpdate, err := app.Test(reqUpdate)
	if err != nil {
		t.Fatalf("PUT /events/%s failed: %v", slug, err)
	}
	if respUpdate.StatusCode != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", respUpdate.StatusCode)
	}

	evtCleared, err := event.GetEventBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetEventBySlug after clear failed: %v", err)
	}
	if evtCleared.Camera != nil {
		t.Errorf("Expected nil camera after clearing, got %v", *evtCleared.Camera)
	}
}


