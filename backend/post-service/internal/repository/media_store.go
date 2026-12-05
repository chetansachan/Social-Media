package repository

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"

	"github.com/chetansachan/socialflow/post-service/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MaxMediaBytes is one upload's budget. It is deliberately below the 64 MB a
// video could be: the bytes live in the same Postgres instance as the rest of
// the app, so a single post must not be able to fill it.
// MaxMediaBytes is the ceiling for one upload. It is deliberately generous:
// a phone photo is routinely 5-20 MB, and refusing those is the difference
// between a working composer and one that argues with the user. At the free
// database's 1 GB that is still forty full-size uploads.
const MaxMediaBytes = 25 << 20

var (
	// ErrMediaTooLarge means the upload exceeded MaxMediaBytes.
	ErrMediaTooLarge = errors.New("media is too large")
	// ErrUnsupportedMedia means the bytes are neither an image nor a video.
	ErrUnsupportedMedia = errors.New("unsupported media type")
	// ErrMediaNotFound means no row holds that id.
	ErrMediaNotFound = errors.New("media not found")
)

// MediaStore keeps uploaded post media in Postgres and hands it back by id.
// The deployment has no object store, and a container's disk does not survive
// a redeploy, so the database is the one place a URL can keep working.
type MediaStore interface {
	Save(ctx context.Context, data []byte, contentType string) (id string, storedType string, size int64, err error)
	Load(ctx context.Context, id string) (contentType string, data []byte, err error)
}

type postgresMediaStore struct {
	db *database.DB
}

// NewMediaStore reads and writes the post_media table.
func NewMediaStore(db *database.DB) MediaStore {
	return &postgresMediaStore{db: db}
}

func (s *postgresMediaStore) Save(ctx context.Context, data []byte, contentType string) (string, string, int64, error) {
	if len(data) == 0 {
		return "", "", 0, ErrUnsupportedMedia
	}
	if len(data) > MaxMediaBytes {
		return "", "", 0, ErrMediaTooLarge
	}

	normalized, ok := normalizeMediaType(data, contentType)
	if !ok {
		return "", "", 0, ErrUnsupportedMedia
	}

	id := uuid.New()
	if _, err := s.db.Writer().Exec(ctx,
		`INSERT INTO post_media (id, content_type, size_bytes, data) VALUES ($1, $2, $3, $4)`,
		id, normalized, int64(len(data)), data,
	); err != nil {
		return "", "", 0, fmt.Errorf("store media: %w", err)
	}

	return id.String(), normalized, int64(len(data)), nil
}

func (s *postgresMediaStore) Load(ctx context.Context, id string) (string, []byte, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", nil, ErrMediaNotFound
	}

	var contentType string
	var data []byte
	if err := s.db.Reader().QueryRow(ctx,
		`SELECT content_type, data FROM post_media WHERE id = $1`, parsed,
	).Scan(&contentType, &data); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, ErrMediaNotFound
		}
		return "", nil, fmt.Errorf("load media: %w", err)
	}

	return contentType, data, nil
}

// normalizeMediaType trusts the declared type only when it is an image or a
// video, and otherwise falls back to sniffing the first bytes. A browser sends
// a useful Content-Type, but curl and a re-uploaded file may not.
func normalizeMediaType(data []byte, declared string) (string, bool) {
	if media, _, err := mime.ParseMediaType(declared); err == nil {
		if isMediaType(media) {
			return media, true
		}
	}

	sniffed := http.DetectContentType(data)
	if isMediaType(sniffed) {
		return sniffed, true
	}

	return "", false
}

func isMediaType(contentType string) bool {
	return len(contentType) > 6 && (contentType[:6] == "image/" || contentType[:6] == "video/")
}
