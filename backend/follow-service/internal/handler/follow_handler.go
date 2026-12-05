package handler

import (
	"context"
	"errors"

	"github.com/chetansachan/socialflow/follow-service/internal/models"
	"github.com/chetansachan/socialflow/follow-service/internal/services"
	followpb "github.com/chetansachan/socialflow/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FollowHandler struct {
	followpb.UnimplementedFollowServiceServer
	followService services.FollowService
}

func NewFollowHandler(followService services.FollowService) *FollowHandler {
	return &FollowHandler{followService: followService}
}

func (h *FollowHandler) FollowUser(ctx context.Context, req *followpb.FollowUserRequest) (*followpb.FollowUserResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.FollowUser(ctx, req.FollowerId, req.FollowingId)
	if err != nil {
		if errors.Is(err, models.ErrCannotFollowSelf) {
			return nil, status.Error(codes.InvalidArgument, "cannot follow yourself")
		}
		if errors.Is(err, models.ErrAlreadyFollowing) {
			return nil, status.Error(codes.AlreadyExists, "already following this user")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to follow user: %v", err)
	}

	return &followpb.FollowUserResponse{
		Message: "Successfully followed user",
	}, nil
}

func (h *FollowHandler) UnfollowUser(ctx context.Context, req *followpb.UnfollowUserRequest) (*followpb.UnfollowUserResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.UnfollowUser(ctx, req.FollowerId, req.FollowingId)
	if err != nil {
		if errors.Is(err, models.ErrRelationNotFound) {
			return nil, status.Error(codes.NotFound, "follow relationship not found")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to unfollow user: %v", err)
	}

	return &followpb.UnfollowUserResponse{
		Message: "Successfully unfollowed user",
	}, nil
}

func (h *FollowHandler) GetFollowers(ctx context.Context, req *followpb.GetFollowersRequest) (*followpb.GetFollowersResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	followerIDs, err := h.followService.GetFollowers(ctx, req.UserId)
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get followers: %v", err)
	}

	return &followpb.GetFollowersResponse{
		FollowerIds: followerIDs,
	}, nil
}

func (h *FollowHandler) GetFollowing(ctx context.Context, req *followpb.GetFollowingRequest) (*followpb.GetFollowingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	followingIDs, err := h.followService.GetFollowing(ctx, req.UserId)
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get following: %v", err)
	}

	return &followpb.GetFollowingResponse{
		FollowingIds: followingIDs,
	}, nil
}

func (h *FollowHandler) GetFollowCounts(ctx context.Context, req *followpb.GetFollowCountsRequest) (*followpb.GetFollowCountsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	counts, err := h.followService.GetFollowCounts(ctx, req.UserId)
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get follow counts: %v", err)
	}

	return &followpb.GetFollowCountsResponse{
		FollowersCount: int32(counts.FollowersCount),
		FollowingCount: int32(counts.FollowingCount),
	}, nil
}

func (h *FollowHandler) GetFollowStatus(ctx context.Context, req *followpb.GetFollowStatusRequest) (*followpb.GetFollowStatusResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	state, err := h.followService.GetFollowState(ctx, req.FollowerId, req.FollowingId)
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get follow status: %v", err)
	}

	return &followpb.GetFollowStatusResponse{
		IsFollowing: state.IsFollowing,
		IsRequested: state.IsRequested,
		FollowedBy:  state.FollowedBy,
	}, nil
}

func (h *FollowHandler) RemoveFollower(ctx context.Context, req *followpb.RemoveFollowerRequest) (*followpb.RemoveFollowerResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.RemoveFollower(ctx, req.UserId, req.FollowerId)
	if err != nil {
		if errors.Is(err, models.ErrRelationNotFound) {
			return nil, status.Error(codes.NotFound, "follow relationship not found")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to remove follower: %v", err)
	}

	return &followpb.RemoveFollowerResponse{
		Message: "Successfully removed follower",
	}, nil
}

// SendFollowRequest records a follow request from a viewer to a private
// account. The gateway decides when a request is required; this handler only
// enforces the invariants every request shares.
func (h *FollowHandler) SendFollowRequest(ctx context.Context, req *followpb.SendFollowRequestRequest) (*followpb.SendFollowRequestResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.SendFollowRequest(ctx, req.GetRequesterId(), req.GetTargetId())
	if err != nil {
		if errors.Is(err, models.ErrCannotFollowSelf) {
			return nil, status.Error(codes.InvalidArgument, "cannot follow yourself")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to send follow request: %v", err)
	}

	return &followpb.SendFollowRequestResponse{Message: "Follow request sent"}, nil
}

// CancelFollowRequest withdraws a pending request.
func (h *FollowHandler) CancelFollowRequest(ctx context.Context, req *followpb.CancelFollowRequestRequest) (*followpb.CancelFollowRequestResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.CancelFollowRequest(ctx, req.GetRequesterId(), req.GetTargetId())
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to cancel follow request: %v", err)
	}

	return &followpb.CancelFollowRequestResponse{Message: "Follow request cancelled"}, nil
}

// AcceptFollowRequest approves a request and creates the follow edge. Only the
// target can accept, and the service enforces that the request still exists.
func (h *FollowHandler) AcceptFollowRequest(ctx context.Context, req *followpb.AcceptFollowRequestRequest) (*followpb.AcceptFollowRequestResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.AcceptFollowRequest(ctx, req.GetTargetId(), req.GetRequesterId())
	if err != nil {
		if errors.Is(err, models.ErrRequestNotFound) {
			return nil, status.Error(codes.NotFound, "follow request not found")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to accept follow request: %v", err)
	}

	return &followpb.AcceptFollowRequestResponse{Message: "Follow request accepted"}, nil
}

// RejectFollowRequest discards a request without creating an edge.
func (h *FollowHandler) RejectFollowRequest(ctx context.Context, req *followpb.RejectFollowRequestRequest) (*followpb.RejectFollowRequestResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	err := h.followService.RejectFollowRequest(ctx, req.GetTargetId(), req.GetRequesterId())
	if err != nil {
		if errors.Is(err, models.ErrRequestNotFound) {
			return nil, status.Error(codes.NotFound, "follow request not found")
		}
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to reject follow request: %v", err)
	}

	return &followpb.RejectFollowRequestResponse{Message: "Follow request rejected"}, nil
}

func (h *FollowHandler) GetFollowRequests(ctx context.Context, req *followpb.GetFollowRequestsRequest) (*followpb.GetFollowRequestsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	requesterIDs, err := h.followService.GetFollowRequests(ctx, req.GetUserId())
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get follow requests: %v", err)
	}

	return &followpb.GetFollowRequestsResponse{RequesterIds: requesterIDs}, nil
}

// GetFollowRelations answers the batch lookup behind a page of people.
func (h *FollowHandler) GetFollowRelations(ctx context.Context, req *followpb.GetFollowRelationsRequest) (*followpb.GetFollowRelationsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request cannot be nil")
	}

	relations, err := h.followService.GetFollowRelations(ctx, req.GetViewerId(), req.GetUserIds())
	if err != nil {
		if errors.Is(err, models.ErrInvalidID) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to get follow relations: %v", err)
	}

	out := make([]*followpb.FollowRelation, 0, len(relations))
	for _, relation := range relations {
		out = append(out, &followpb.FollowRelation{
			UserId:        relation.UserID.String(),
			IsFollowing:   relation.IsFollowing,
			FollowsViewer: relation.FollowedBy,
			IsRequested:   relation.IsRequested,
		})
	}

	return &followpb.GetFollowRelationsResponse{Relations: out}, nil
}
