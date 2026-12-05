package handler

import (
	"context"
	"errors"
	"time"

	"github.com/chetansachan/socialflow/post-service/internal/models"
	"github.com/chetansachan/socialflow/post-service/internal/repository"
	"github.com/chetansachan/socialflow/post-service/internal/services"
	postpb "github.com/chetansachan/socialflow/proto"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PostHandler struct {
	postpb.UnimplementedPostServiceServer
	postService services.PostService
	// media is optional: the gRPC API is useful without a media store (tests,
	// a deployment that fronts Cloudinary), so it is attached separately.
	media repository.MediaStore
}

func NewPostHandler(postService services.PostService) *PostHandler {
	return &PostHandler{postService: postService}
}

// WithMediaStore attaches the store behind StoreMedia and ReadMedia.
func (h *PostHandler) WithMediaStore(store repository.MediaStore) *PostHandler {
	h.media = store
	return h
}

func formatTimestamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (h *PostHandler) CreatePost(ctx context.Context, req *postpb.CreatePostRequest) (*postpb.CreatePostResponse, error) {
	authorId, err := uuid.Parse(req.AuthorId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid author ID format: %v", err)
	}

	input := models.CreatePostInput{
		AuthorID: authorId,
		Content:  req.Content,
		MediaURL: req.MediaUrl,
		IsPublic: req.IsPublic,
	}

	post, err := h.postService.CreatePost(ctx, input)
	if err != nil {
		if errors.Is(err, models.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, "Invalid Input")
		}

		return nil, status.Errorf(codes.Internal, "failed to create post: %v", err)
	}

	return &postpb.CreatePostResponse{
		Post: &postpb.Post{
			Id:           post.ID.String(),
			AuthorId:     post.AuthorID.String(),
			Content:      post.Content,
			MediaUrl:     post.MediaURL,
			IsPublic:     post.IsPublic,
			LikeCount:    int32(post.LikeCount),
			CommentCount: int32(post.CommentCount),
			CreatedAt:    post.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(post.UpdatedAt),
		},
	}, nil
}

func (h *PostHandler) GetPostById(ctx context.Context, input *postpb.PostByIdRequest) (*postpb.PostByIdResponse, error) {
	res, err := h.postService.GetPostById(ctx, input.Id)
	if err != nil {
		if errors.Is(err, models.ErrPostNotFound) {
			return &postpb.PostByIdResponse{}, status.Error(codes.NotFound, "Post Not Found")
		}
		return nil, status.Errorf(codes.Internal, "failed to find post %v", err)
	}

	return &postpb.PostByIdResponse{
		Post: &postpb.Post{
			Id:           res.ID.String(),
			AuthorId:     res.AuthorID.String(),
			Content:      res.Content,
			MediaUrl:     res.MediaURL,
			IsPublic:     res.IsPublic,
			LikeCount:    int32(res.LikeCount),
			CommentCount: int32(res.CommentCount),
			CreatedAt:    res.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(res.UpdatedAt),
		},
	}, nil
}

func (h *PostHandler) GetAllPosts(ctx context.Context, input *postpb.AllPostRequest) (*postpb.AllPostResponse, error) {
	posts, err := h.postService.GetAllPost(ctx, input.AuthorId)
	if err != nil {
		if errors.Is(err, models.ErrPostNotFound) {
			return &postpb.AllPostResponse{}, status.Error(codes.NotFound, "Post Not Found")
		}
		return nil, status.Errorf(codes.Internal, "failed to find post %v", err)
	}

	Posts := make([]*postpb.Post, 0, len(posts))

	for _, res := range posts {
		Posts = append(Posts, &postpb.Post{
			Id:           res.ID.String(),
			AuthorId:     res.AuthorID.String(),
			Content:      res.Content,
			MediaUrl:     res.MediaURL,
			IsPublic:     res.IsPublic,
			LikeCount:    int32(res.LikeCount),
			CommentCount: int32(res.CommentCount),
			CreatedAt:    res.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(res.UpdatedAt),
		})
	}

	return &postpb.AllPostResponse{
		Post: Posts,
	}, nil
}

func (h *PostHandler) DeletePost(ctx context.Context, input *postpb.DeletePostRequest) (*postpb.DeletePostResponse, error) {
	_, err := h.postService.DeletePost(ctx, input.PostId, input.AuthorId)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrPostNotFound):
			return nil, status.Error(codes.NotFound, "Post Not Found")
		case errors.Is(err, models.ErrUnauthorized):
			return nil, status.Error(codes.PermissionDenied, "not authorized to delete this post")
		case errors.Is(err, models.ErrInvalidInput):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return &postpb.DeletePostResponse{}, status.Errorf(codes.Internal, "Error Deleting Post: %v", err)
	}

	return &postpb.DeletePostResponse{
		Message: "Post Deleted Successfully",
	}, nil
}

func (h *PostHandler) UpdatePost(ctx context.Context, req *postpb.UpdatePostRequest) (*postpb.UpdatePostResponse, error) {
	input := models.UpdatePostInput{
		Content:  req.Content,
		IsPublic: req.IsPublic,
	}

	post, err := h.postService.UpdatePost(ctx, input, req.PostId, req.AuthorId)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrPostNotFound):
			return nil, status.Error(codes.NotFound, "Post Not Found")
		case errors.Is(err, models.ErrUnauthorized):
			return nil, status.Error(codes.PermissionDenied, "not authorized to update this post")
		case errors.Is(err, models.ErrInvalidInput):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return nil, status.Errorf(codes.Internal, "failed to update post: %v", err)
	}

	return &postpb.UpdatePostResponse{
		Post: &postpb.Post{
			Id:           post.ID.String(),
			AuthorId:     post.AuthorID.String(),
			Content:      post.Content,
			MediaUrl:     post.MediaURL,
			IsPublic:     post.IsPublic,
			LikeCount:    int32(post.LikeCount),
			CommentCount: int32(post.CommentCount),
			CreatedAt:    post.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(post.UpdatedAt),
		},
	}, nil
}

func (h *PostHandler) GetAllArchivedPosts(ctx context.Context, input *postpb.AllArchivedPostRequest) (*postpb.AllArchivedPostResponse, error) {
	posts, err := h.postService.GetAllArchivedPost(ctx, input.AuthorId)
	if err != nil {
		if errors.Is(err, models.ErrPostNotFound) {
			return &postpb.AllArchivedPostResponse{}, status.Error(codes.NotFound, "Post Not Found")
		}
		return nil, status.Errorf(codes.Internal, "failed to find post %v", err)
	}

	Posts := make([]*postpb.Post, 0, len(posts))

	for _, res := range posts {
		Posts = append(Posts, &postpb.Post{
			Id:           res.ID.String(),
			AuthorId:     res.AuthorID.String(),
			Content:      res.Content,
			MediaUrl:     res.MediaURL,
			IsPublic:     res.IsPublic,
			LikeCount:    int32(res.LikeCount),
			CommentCount: int32(res.CommentCount),
			CreatedAt:    res.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(res.UpdatedAt),
		})
	}

	return &postpb.AllArchivedPostResponse{
		Post: Posts,
	}, nil
}

func (h *PostHandler) GetArchivedPostById(ctx context.Context, input *postpb.ArchivedPostByIdRequest) (*postpb.ArchivedPostByIdResponse, error) {
	post, err := h.postService.GetArchivedPostById(ctx, input.Id)
	if err != nil {
		if errors.Is(err, models.ErrPostNotFound) {
			return &postpb.ArchivedPostByIdResponse{}, status.Error(codes.NotFound, "Post Not Found")
		}
		return nil, status.Errorf(codes.Internal, "failed to find post %v", err)
	}

	return &postpb.ArchivedPostByIdResponse{
		Post: &postpb.Post{
			Id:           post.ID.String(),
			AuthorId:     post.AuthorID.String(),
			Content:      post.Content,
			MediaUrl:     post.MediaURL,
			IsPublic:     post.IsPublic,
			LikeCount:    int32(post.LikeCount),
			CommentCount: int32(post.CommentCount),
			CreatedAt:    post.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(post.UpdatedAt),
		},
	}, nil
}

func (h *PostHandler) MovePostToArchived(ctx context.Context, input *postpb.MovePostToArchivedRequest) (*postpb.MovePostToArchivedResponse, error) {
	_, err := h.postService.MovePostToArchive(ctx, input.PostId, input.AuthorId)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrPostNotFound):
			return nil, status.Error(codes.NotFound, "Post Not Found")
		case errors.Is(err, models.ErrUnauthorized):
			return nil, status.Error(codes.PermissionDenied, "not authorized to archive this post")
		case errors.Is(err, models.ErrInvalidInput):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}

		return &postpb.MovePostToArchivedResponse{}, status.Errorf(codes.Internal, "Error Moving Post to Archive: %v", err)
	}

	return &postpb.MovePostToArchivedResponse{
		Message: "Post Moved to Archive Successfully",
	}, nil
}

func (h *PostHandler) LikePost(ctx context.Context, req *postpb.LikePostRequest) (*postpb.LikePostResponse, error) {
	isLiked, err := h.postService.LikePost(ctx, req.GetPostId(), req.GetUserId())
	if err != nil {
		if errors.Is(err, models.ErrPostNotFound) {
			return nil, status.Error(codes.NotFound, "Post Not Found")
		}
		return nil, status.Errorf(codes.Internal, "failed to like post: %v", err)
	}

	msg := "Post unliked successfully"
	if isLiked {
		msg = "Post liked successfully"
	}

	return &postpb.LikePostResponse{
		IsLiked: isLiked,
		Message: msg,
	}, nil
}

func (h *PostHandler) GetAllPostLikers(ctx context.Context, req *postpb.GetAllPostLikersRequest) (*postpb.GetAllPostLikersResponse, error) {
	likers, err := h.postService.GetAllPostLikers(ctx, req.GetPostId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get post likers: %v", err)
	}

	return &postpb.GetAllPostLikersResponse{
		UserIds: likers,
	}, nil
}

func (h *PostHandler) GetAllLikedPosts(ctx context.Context, req *postpb.GetAllLikedPostsRequest) (*postpb.GetAllLikedPostsResponse, error) {
	posts, err := h.postService.GetAllLikedPosts(ctx, req.GetUserId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get liked posts: %v", err)
	}

	postsPB := make([]*postpb.Post, 0, len(posts))
	for _, p := range posts {
		postsPB = append(postsPB, &postpb.Post{
			Id:           p.ID.String(),
			AuthorId:     p.AuthorID.String(),
			Content:      p.Content,
			MediaUrl:     p.MediaURL,
			IsPublic:     p.IsPublic,
			LikeCount:    int32(p.LikeCount),
			CommentCount: int32(p.CommentCount),
			CreatedAt:    p.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    formatTimestamp(p.UpdatedAt),
		})
	}

	return &postpb.GetAllLikedPostsResponse{
		Post: postsPB,
	}, nil
}

func (h *PostHandler) GetLikeStates(ctx context.Context, req *postpb.GetLikeStatesRequest) (*postpb.GetLikeStatesResponse, error) {
	states, err := h.postService.GetLikeStates(ctx, req.GetUserId(), req.GetPostIds())
	if err != nil {
		if errors.Is(err, models.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, "invalid user id")
		}
		return nil, status.Errorf(codes.Internal, "failed to get like states: %v", err)
	}
	return &postpb.GetLikeStatesResponse{Liked: states}, nil
}

func (h *PostHandler) GetUploadSignature(ctx context.Context, req *postpb.GetUploadSignatureRequest) (*postpb.GetUploadSignatureResponse, error) {
	signature, err := h.postService.CreateUploadSignature(ctx, req.GetUserId(), req.GetResourceType(), req.GetFolder())
	if err != nil {
		if errors.Is(err, models.ErrInvalidInput) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.FailedPrecondition, "failed to sign upload: %v", err)
	}

	return &postpb.GetUploadSignatureResponse{
		CloudName: signature.CloudName,
		ApiKey:    signature.APIKey,
		Timestamp: signature.Timestamp,
		Signature: signature.Signature,
		Folder:    signature.Folder,
		PublicId:  signature.PublicID,
		UploadUrl: signature.UploadURL,
		ExpiresAt: signature.ExpiresAt,
	}, nil
}

func toPostPB(post *models.Post) *postpb.Post {
	if post == nil {
		return nil
	}
	return &postpb.Post{
		Id:           post.ID.String(),
		AuthorId:     post.AuthorID.String(),
		Content:      post.Content,
		MediaUrl:     post.MediaURL,
		IsPublic:     post.IsPublic,
		LikeCount:    int32(post.LikeCount),
		CommentCount: int32(post.CommentCount),
		CreatedAt:    post.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    formatTimestamp(post.UpdatedAt),
	}
}

func (h *PostHandler) SearchPosts(ctx context.Context, req *postpb.SearchPostsRequest) (*postpb.SearchPostsResponse, error) {
	posts, err := h.postService.SearchPosts(ctx, req.GetQuery(), req.GetLimit())
	if err != nil {
		if errors.Is(err, models.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Errorf(codes.Internal, "failed to search posts: %v", err)
	}

	results := make([]*postpb.Post, 0, len(posts))
	for i := range posts {
		results = append(results, toPostPB(&posts[i]))
	}

	return &postpb.SearchPostsResponse{Posts: results}, nil
}
