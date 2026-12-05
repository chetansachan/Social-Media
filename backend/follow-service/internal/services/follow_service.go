package services

import (
	"context"
	"fmt"

	"github.com/chetansachan/socialflow/follow-service/internal/models"
	"github.com/chetansachan/socialflow/follow-service/internal/repository"
	"github.com/google/uuid"
)

type FollowService interface {
	FollowUser(ctx context.Context, followerID, followingID string) error
	UnfollowUser(ctx context.Context, followerID, followingID string) error
	GetFollowers(ctx context.Context, userID string) ([]string, error)
	GetFollowing(ctx context.Context, userID string) ([]string, error)
	GetFollowCounts(ctx context.Context, userID string) (*models.FollowCounts, error)
	GetFollowState(ctx context.Context, viewerID, targetID string) (*models.FollowState, error)
	GetFollowRelations(ctx context.Context, viewerID string, userIDs []string) ([]models.FollowRelation, error)
	RemoveFollower(ctx context.Context, userID, followerID string) error
	SendFollowRequest(ctx context.Context, requesterID, targetID string) error
	CancelFollowRequest(ctx context.Context, requesterID, targetID string) error
	AcceptFollowRequest(ctx context.Context, targetID, requesterID string) error
	RejectFollowRequest(ctx context.Context, targetID, requesterID string) error
	GetFollowRequests(ctx context.Context, userID string) ([]string, error)
}

type followService struct {
	followRepo repository.FollowRepository
}

func NewFollowService(followRepo repository.FollowRepository) FollowService {
	return &followService{followRepo: followRepo}
}

// parsePair validates the two ids every write shares. Callers pass ids in the
// order the operation reads them (actor, subject), so the error names the
// right side of the pair.
func parsePair(firstID, secondID, firstLabel, secondLabel string) (uuid.UUID, uuid.UUID, error) {
	if firstID == "" || secondID == "" {
		return uuid.Nil, uuid.Nil, models.ErrInvalidID
	}

	first, err := uuid.Parse(firstID)
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("%w: invalid %s", models.ErrInvalidID, firstLabel)
	}
	second, err := uuid.Parse(secondID)
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("%w: invalid %s", models.ErrInvalidID, secondLabel)
	}
	return first, second, nil
}

func (s *followService) FollowUser(ctx context.Context, followerID, followingID string) error {
	if followerID == followingID {
		return models.ErrCannotFollowSelf
	}

	follower, following, err := parsePair(followerID, followingID, "follower id", "following id")
	if err != nil {
		return err
	}

	return s.followRepo.FollowUser(ctx, follower, following)
}

func (s *followService) UnfollowUser(ctx context.Context, followerID, followingID string) error {
	follower, following, err := parsePair(followerID, followingID, "follower id", "following id")
	if err != nil {
		return err
	}

	return s.followRepo.UnfollowUser(ctx, follower, following)
}

func (s *followService) GetFollowers(ctx context.Context, userID string) ([]string, error) {
	user, err := parseOne(userID, "user id")
	if err != nil {
		return nil, err
	}

	followerIDs, err := s.followRepo.GetFollowers(ctx, user)
	if err != nil {
		return nil, err
	}

	return stringify(followerIDs), nil
}

func (s *followService) GetFollowing(ctx context.Context, userID string) ([]string, error) {
	user, err := parseOne(userID, "user id")
	if err != nil {
		return nil, err
	}

	followingIDs, err := s.followRepo.GetFollowing(ctx, user)
	if err != nil {
		return nil, err
	}

	return stringify(followingIDs), nil
}

func (s *followService) GetFollowCounts(ctx context.Context, userID string) (*models.FollowCounts, error) {
	user, err := parseOne(userID, "user id")
	if err != nil {
		return nil, err
	}

	return s.followRepo.GetFollowCounts(ctx, user)
}

func (s *followService) GetFollowState(ctx context.Context, viewerID, targetID string) (*models.FollowState, error) {
	viewer, target, err := parsePair(viewerID, targetID, "viewer id", "target id")
	if err != nil {
		return nil, err
	}

	return s.followRepo.GetFollowState(ctx, viewer, target)
}

func (s *followService) GetFollowRelations(ctx context.Context, viewerID string, userIDs []string) ([]models.FollowRelation, error) {
	viewer, err := parseOne(viewerID, "viewer id")
	if err != nil {
		return nil, err
	}

	parsed := make([]uuid.UUID, 0, len(userIDs))
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	for _, raw := range userIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			// One malformed id should not fail the page; the caller already
			// knows which users it asked about.
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		parsed = append(parsed, id)
	}

	return s.followRepo.GetFollowRelations(ctx, viewer, parsed)
}

func (s *followService) RemoveFollower(ctx context.Context, userID, followerID string) error {
	user, follower, err := parsePair(userID, followerID, "user id", "follower id")
	if err != nil {
		return err
	}

	return s.followRepo.RemoveFollower(ctx, user, follower)
}

func (s *followService) SendFollowRequest(ctx context.Context, requesterID, targetID string) error {
	if requesterID == targetID {
		return models.ErrCannotFollowSelf
	}

	requester, target, err := parsePair(requesterID, targetID, "requester id", "target id")
	if err != nil {
		return err
	}

	return s.followRepo.SendFollowRequest(ctx, requester, target)
}

func (s *followService) CancelFollowRequest(ctx context.Context, requesterID, targetID string) error {
	requester, target, err := parsePair(requesterID, targetID, "requester id", "target id")
	if err != nil {
		return err
	}

	return s.followRepo.CancelFollowRequest(ctx, requester, target)
}

func (s *followService) AcceptFollowRequest(ctx context.Context, targetID, requesterID string) error {
	target, requester, err := parsePair(targetID, requesterID, "target id", "requester id")
	if err != nil {
		return err
	}

	return s.followRepo.AcceptFollowRequest(ctx, target, requester)
}

func (s *followService) RejectFollowRequest(ctx context.Context, targetID, requesterID string) error {
	target, requester, err := parsePair(targetID, requesterID, "target id", "requester id")
	if err != nil {
		return err
	}

	return s.followRepo.RejectFollowRequest(ctx, target, requester)
}

func (s *followService) GetFollowRequests(ctx context.Context, userID string) ([]string, error) {
	user, err := parseOne(userID, "user id")
	if err != nil {
		return nil, err
	}

	requesterIDs, err := s.followRepo.GetFollowRequests(ctx, user)
	if err != nil {
		return nil, err
	}

	return stringify(requesterIDs), nil
}

func parseOne(id, label string) (uuid.UUID, error) {
	if id == "" {
		return uuid.Nil, models.ErrInvalidID
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid %s", models.ErrInvalidID, label)
	}
	return parsed, nil
}

func stringify(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
