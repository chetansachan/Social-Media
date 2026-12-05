package handler

import (
	"context"
	"errors"

	"github.com/chetansachan/socialflow/post-service/internal/repository"
	postpb "github.com/chetansachan/socialflow/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// StoreMedia writes one uploaded file and returns its id. The gateway turns
// that id into a public /media/{id} URL, which is what a post then stores as
// its media_url.
func (h *PostHandler) StoreMedia(ctx context.Context, input *postpb.StoreMediaRequest) (*postpb.StoreMediaResponse, error) {
	if h.media == nil {
		return nil, status.Error(codes.Unavailable, "media storage is not configured")
	}

	id, storedType, size, err := h.media.Save(ctx, input.GetData(), input.GetContentType())
	switch {
	case errors.Is(err, repository.ErrMediaTooLarge):
		return nil, status.Errorf(codes.InvalidArgument, "media must be at most %d MB", repository.MaxMediaBytes>>20)
	case errors.Is(err, repository.ErrUnsupportedMedia):
		return nil, status.Error(codes.InvalidArgument, "media must be an image or a video")
	case err != nil:
		return nil, status.Errorf(codes.Internal, "store media: %v", err)
	}

	return &postpb.StoreMediaResponse{
		Id:          id,
		ContentType: storedType,
		Size:        size,
	}, nil
}

// ReadMedia serves the bytes back for /media/{id}.
func (h *PostHandler) ReadMedia(ctx context.Context, input *postpb.ReadMediaRequest) (*postpb.ReadMediaResponse, error) {
	if h.media == nil {
		return nil, status.Error(codes.Unavailable, "media storage is not configured")
	}

	contentType, data, err := h.media.Load(ctx, input.GetId())
	switch {
	case errors.Is(err, repository.ErrMediaNotFound):
		return nil, status.Error(codes.NotFound, "media not found")
	case err != nil:
		return nil, status.Errorf(codes.Internal, "read media: %v", err)
	}

	return &postpb.ReadMediaResponse{ContentType: contentType, Data: data}, nil
}
