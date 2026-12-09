package event

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/strbagus/gof-gallery/internal/database"
	res "github.com/strbagus/gof-gallery/pkg/response"
)

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		trimmed := strings.TrimSpace(t)
		if trimmed != "" && !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out
}

func buildListEventFilters(param *ListEventRequest) (string, []any) {
	whereClause := ""
	filterArgs := []any{}

	if param.Search != "" {
		placeholderIdx := len(filterArgs) + 1
		whereClause += fmt.Sprintf(" and (e.name ilike $%d or e.slug ilike $%d)", placeholderIdx, placeholderIdx)
		filterArgs = append(filterArgs, "%"+param.Search+"%")
	}

	if param.IsPrivate != nil {
		isPrivateVal := *param.IsPrivate == 1
		placeholderIdx := len(filterArgs) + 1
		whereClause += fmt.Sprintf(" and e.is_private = $%d", placeholderIdx)
		filterArgs = append(filterArgs, isPrivateVal)
	}

	if tag := strings.TrimSpace(param.Tag); tag != "" {
		placeholderIdx := len(filterArgs) + 1
		whereClause += fmt.Sprintf(" and e.tags @> ARRAY[$%d]::text[]", placeholderIdx)
		filterArgs = append(filterArgs, tag)
	}

	return whereClause, filterArgs
}

func GetListEvent(ctx context.Context, param *ListEventRequest) ([]EventResponse, res.Metadata, error) {
	result := make([]EventResponse, 0)
	var meta res.Metadata

	whereClause, filterArgs := buildListEventFilters(param)

	limitIdx := len(filterArgs) + 1
	offsetIdx := len(filterArgs) + 2

	query := fmt.Sprintf(`
		select
			e.id,
			e.created_at,
			e."name",
			e.slug,
			e.location,
			e.date,
			e.description,
			e.camera,
			e.is_private,
			coalesce(e.tags, '{}'),
			(select count(*) from public.photos p where p.event_id = e.id) as total_photos,
			coalesce(e.thumbnail, (select p.preview from public.photos p where p.event_id = e.id order by p.created_at asc limit 1)) as thumbnail
		from
			public.events e
		where e.deleted_at is null %s
		order by e.%v %v
		limit $%d offset $%d
	`, whereClause, param.OrderBy, param.OrderDir, limitIdx, offsetIdx)

	mainArgs := append(filterArgs, param.Limit, (param.Page-1)*param.Limit)

	rows, err := database.PgxPool.Query(ctx, query, mainArgs...)
	if err != nil {
		return nil, meta, err
	}
	defer rows.Close()
	for rows.Next() {
		var item EventResponse
		if err := rows.Scan(
			&item.ID,
			&item.CreatedAt,
			&item.Name,
			&item.Slug,
			&item.Location,
			&item.Date,
			&item.Description,
			&item.Camera,
			&item.IsPrivate,
			&item.Tags,
			&item.TotalPhotos,
			&item.Thumbnail,
		); err != nil {
			return nil, meta, err
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		result = append(result, item)
	}

	totalQuery := fmt.Sprintf(`
		select
			count(*)
		from
			public.events e
		where e.deleted_at is null %s
	`, whereClause)

	var totalRecords int
	err = database.PgxPool.QueryRow(ctx, totalQuery, filterArgs...).Scan(&totalRecords)
	if err != nil {
		return nil, meta, err
	}

	meta = res.Metadata{
		Total:    totalRecords,
		Page:     param.Page,
		Limit:    param.Limit,
		OrderBy:  &param.OrderBy,
		OrderDir: &param.OrderDir,
	}

	return result, meta, nil
}

func CreateEvent(ctx context.Context, req *CreateRequest) error {
	tags := normalizeTags(req.Tags)
	_, err := database.PgxPool.Exec(ctx, `
		insert into public.events (name, slug, location, date, description, camera, is_private, tags, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, now())
	`, req.Name, req.Slug, req.Location, req.Date, req.Description, req.Camera, req.IsPrivate, tags)

	return err
}

func GetEventBySlug(ctx context.Context, slug string) (EventDetailResponse, error) {
	var item EventDetailResponse
	query := `
		select
			e.id,
			e.created_at,
			e."name",
			e.slug,
			e.location,
			e.date,
			e.description,
			e.camera,
			e.is_private,
			coalesce(e.tags, '{}'),
			(select count(*) from public.photos p where p.event_id = e.id) as total_photos,
			coalesce(e.thumbnail, (select p.preview from public.photos p where p.event_id = e.id order by p.created_at asc limit 1)) as thumbnail
		from
			public.events e
		where e.slug = $1 and e.deleted_at is null
	`
	err := database.PgxPool.QueryRow(ctx, query, slug).Scan(
		&item.ID,
		&item.CreatedAt,
		&item.Name,
		&item.Slug,
		&item.Location,
		&item.Date,
		&item.Description,
		&item.Camera,
		&item.IsPrivate,
		&item.Tags,
		&item.TotalPhotos,
		&item.Thumbnail,
	)
	if item.Tags == nil {
		item.Tags = []string{}
	}
	return item, err
}

func InsertEventAccessToken(ctx context.Context, token string, eventID int, expiresAt *time.Time) (*EventAccessToken, error) {
	var item EventAccessToken
	query := `
		insert into public.event_access_tokens (token, event_id, expires_at)
		values ($1, $2, $3)
		returning id, token, event_id, created_at, expires_at
	`
	err := database.PgxPool.QueryRow(ctx, query, token, eventID, expiresAt).Scan(
		&item.ID,
		&item.Token,
		&item.EventID,
		&item.CreatedAt,
		&item.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func GetActiveTokensByEventSlug(ctx context.Context, slug string) ([]EventAccessToken, error) {
	result := make([]EventAccessToken, 0)
	query := `
		select
			eat.id,
			eat.token,
			eat.event_id,
			eat.created_at,
			eat.expires_at
		from
			public.event_access_tokens eat
		join
			public.events e on eat.event_id = e.id
		where
			e.slug = $1
			and e.deleted_at is null
			and (eat.expires_at is null or eat.expires_at > now())
		order by
			eat.created_at desc
	`
	rows, err := database.PgxPool.Query(ctx, query, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item EventAccessToken
		if err := rows.Scan(
			&item.ID,
			&item.Token,
			&item.EventID,
			&item.CreatedAt,
			&item.ExpiresAt,
		); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func DeleteEventAccessToken(ctx context.Context, token string) error {
	_, err := database.PgxPool.Exec(ctx, `
		delete from public.event_access_tokens
		where token = $1
	`, token)
	return err
}

func UpdateEventRepo(ctx context.Context, currentSlug string, req *UpdateRequest) error {
	tags := normalizeTags(req.Tags)
	_, err := database.PgxPool.Exec(ctx, `
		update public.events
		set name = $1, slug = $2, location = $3, date = $4, description = $5, camera = $6, is_private = $7, tags = $8
		where slug = $9 and deleted_at is null
	`, req.Name, req.Slug, req.Location, req.Date, req.Description, req.Camera, req.IsPrivate, tags, currentSlug)
	return err
}

func DeleteEventRepo(ctx context.Context, slug string) error {
	_, err := database.PgxPool.Exec(ctx, `
		update public.events
		set deleted_at = now()
		where slug = $1 and deleted_at is null
	`, slug)
	return err
}

func PhotoBelongsToEvent(ctx context.Context, slug, preview string) (bool, error) {
	var exists bool
	err := database.PgxPool.QueryRow(ctx, `
		select exists(
			select 1
			from public.photos p
			join public.events e on e.id = p.event_id
			where e.slug = $1 and e.deleted_at is null and p.preview = $2
		)
	`, slug, preview).Scan(&exists)
	return exists, err
}

func UpdateEventThumbnail(ctx context.Context, slug, preview string) error {
	_, err := database.PgxPool.Exec(ctx, `
		update public.events
		set thumbnail = $2
		where slug = $1 and deleted_at is null
	`, slug, preview)
	return err
}

// GetEventSaltBySlug returns the salt and is_private flag for an event by slug.
func GetEventSaltBySlug(ctx context.Context, slug string) (string, bool, error) {
	var salt string
	var isPrivate bool
	query := `
		select coalesce(e.salt, ''), e.is_private
		from public.events e
		where e.slug = $1 and e.deleted_at is null
	`
	err := database.PgxPool.QueryRow(ctx, query, slug).Scan(&salt, &isPrivate)
	return salt, isPrivate, err
}

// VerifyEventAccess checks whether a request is allowed to access photos for an event.
// Public events are always allowed; private events require a valid, non-expired token in event_access_tokens.
func VerifyEventAccess(ctx context.Context, slug, token string) (isPrivate bool, allowed bool, err error) {
	_, isPrivate, err = GetEventSaltBySlug(ctx, slug)
	if err != nil {
		return false, false, err
	}
	if !isPrivate {
		return false, true, nil
	}
	if token == "" {
		return true, false, nil
	}

	var exists bool
	query := `
		select exists (
			select 1
			from public.event_access_tokens eat
			join public.events e on e.id = eat.event_id
			where e.slug = $1
				and e.deleted_at is null
				and eat.token = $2
				and (eat.expires_at is null or eat.expires_at > now())
		)
	`
	err = database.PgxPool.QueryRow(ctx, query, slug, token).Scan(&exists)
	if err != nil {
		return true, false, err
	}
	return true, exists, nil
}

func GetListEventWithSalt(ctx context.Context, param *ListEventRequest) ([]EventWithSaltResponse, res.Metadata, error) {
	result := make([]EventWithSaltResponse, 0)
	var meta res.Metadata

	whereClause, filterArgs := buildListEventFilters(param)

	limitIdx := len(filterArgs) + 1
	offsetIdx := len(filterArgs) + 2

	query := fmt.Sprintf(`
		select
			e.id,
			e.created_at,
			e."name",
			e.slug,
			e.location,
			e.date,
			e.description,
			e.camera,
			e.is_private,
			coalesce(e.tags, '{}'),
			coalesce(e.salt, ''),
			(select count(*) from public.photos p where p.event_id = e.id) as total_photos,
			coalesce(e.thumbnail, (select p.preview from public.photos p where p.event_id = e.id order by p.created_at asc limit 1)) as thumbnail
		from
			public.events e
		where e.deleted_at is null %s
		order by e.%v %v
		limit $%d offset $%d
	`, whereClause, param.OrderBy, param.OrderDir, limitIdx, offsetIdx)

	mainArgs := append(filterArgs, param.Limit, (param.Page-1)*param.Limit)

	rows, err := database.PgxPool.Query(ctx, query, mainArgs...)
	if err != nil {
		return nil, meta, err
	}
	defer rows.Close()
	for rows.Next() {
		var item EventWithSaltResponse
		if err := rows.Scan(
			&item.ID,
			&item.CreatedAt,
			&item.Name,
			&item.Slug,
			&item.Location,
			&item.Date,
			&item.Description,
			&item.Camera,
			&item.IsPrivate,
			&item.Tags,
			&item.Salt,
			&item.TotalPhotos,
			&item.Thumbnail,
		); err != nil {
			return nil, meta, err
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		result = append(result, item)
	}

	totalQuery := fmt.Sprintf(`
		select
			count(*)
		from
			public.events e
		where e.deleted_at is null %s
	`, whereClause)

	var totalRecords int
	err = database.PgxPool.QueryRow(ctx, totalQuery, filterArgs...).Scan(&totalRecords)
	if err != nil {
		return nil, meta, err
	}

	meta = res.Metadata{
		Total:    totalRecords,
		Page:     param.Page,
		Limit:    param.Limit,
		OrderBy:  &param.OrderBy,
		OrderDir: &param.OrderDir,
	}

	return result, meta, nil
}




