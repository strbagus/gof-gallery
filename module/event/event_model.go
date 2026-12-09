package event

import (
	req "github.com/strbagus/gof-gallery/pkg/request"
	"time"
)

type Event struct {
	Name        string     `json:"name" db:"name" validate:"required,min=3"`
	Slug        string     `json:"slug" db:"slug" validate:"required"`
	Location    *string    `json:"location" db:"location" validate:"omitempty"`
	Date        *time.Time `json:"date" db:"date" validate:"omitempty"`
	Description *string    `json:"description" db:"description" validate:"omitempty"`
	Camera      *string    `json:"camera" db:"camera" validate:"omitempty,max=255"`
	IsPrivate   bool       `json:"is_private" db:"is_private"`
	Tags        []string   `json:"tags" db:"tags" validate:"omitempty,dive,min=1,max=50"`
}

type EventResponse struct {
	ID          int       `json:"id" db:"id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	TotalPhotos int       `json:"total_photos"`
	Thumbnail   *string   `json:"thumbnail"`
	Event
}

type EventWithSaltResponse struct {
	EventResponse
	Salt string `json:"salt" db:"salt"`
}

type EventDetailResponse struct {
	ID          int       `json:"id" db:"id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	TotalPhotos int       `json:"total_photos"`
	Thumbnail   *string   `json:"thumbnail"`
	Event
}

type CreateRequest struct {
	Event
}

type AccessKeyRequest struct {
	Password string `json:"password" validate:"required"`
}

type ListEventRequest struct {
	req.Pagination
	IsPrivate *int   `query:"is_private" validate:"omitempty,oneof=0 1"`
	Tag       string `query:"tag" validate:"omitempty,max=50"`
}

type EventAccessToken struct {
	ID        int        `json:"id" db:"id"`
	Token     string     `json:"token" db:"token"`
	EventID   int        `json:"event_id" db:"event_id"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt *time.Time `json:"expires_at" db:"expires_at"`
}

type GenerateTokenRequest struct {
	Duration     string `json:"duration" validate:"omitempty,oneof=no_expiry 1d 3d 7d 30d 3m"`
	DurationDays *int   `json:"duration_days" validate:"omitempty,min=1"`
}

type UpdateRequest struct {
	Name        string     `json:"name" validate:"required,min=3"`
	Slug        string     `json:"slug" validate:"required"`
	Location    *string    `json:"location" validate:"omitempty"`
	Date        *time.Time `json:"date" validate:"omitempty"`
	Description *string    `json:"description" validate:"omitempty"`
	Camera      *string    `json:"camera" validate:"omitempty,max=255"`
	IsPrivate   bool       `json:"is_private"`
	Tags        []string   `json:"tags" validate:"omitempty,dive,min=1,max=50"`
}

type SetThumbnailRequest struct {
	Thumbnail string `json:"thumbnail" validate:"required,max=255"`
}
