package repository

import (
	"context"
	"fmt"

	"github.com/chetansachan/socialflow/follow-service/internal/database"
	"github.com/chetansachan/socialflow/follow-service/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FollowRepository interface {
	FollowUser(ctx context.Context, followerID, followingID uuid.UUID) error
	UnfollowUser(ctx context.Context, followerID, followingID uuid.UUID) error
	GetFollowers(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	GetFollowing(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	GetFollowCounts(ctx context.Context, userID uuid.UUID) (*models.FollowCounts, error)
	GetFollowState(ctx context.Context, viewerID, targetID uuid.UUID) (*models.FollowState, error)
	GetFollowRelations(ctx context.Context, viewerID uuid.UUID, userIDs []uuid.UUID) ([]models.FollowRelation, error)
	RemoveFollower(ctx context.Context, userID, followerID uuid.UUID) error

	// Requests. Accepting is the only path that creates a follow edge from a
	// request; the two rows move together or not at all.
	SendFollowRequest(ctx context.Context, requesterID, targetID uuid.UUID) error
	CancelFollowRequest(ctx context.Context, requesterID, targetID uuid.UUID) error
	AcceptFollowRequest(ctx context.Context, targetID, requesterID uuid.UUID) error
	RejectFollowRequest(ctx context.Context, targetID, requesterID uuid.UUID) error
	GetFollowRequests(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

type followRepository struct {
	writer *pgxpool.Pool
	reader *pgxpool.Pool
}

// NewFollowRepository builds a repository over the primary and read pools.
// Follow status reads the primary because it drives the follow button and must
// reflect the user's own last action; heavier list and count reads use the
// replica.
func NewFollowRepository(db *database.DB) FollowRepository {
	return &followRepository{
		writer: db.Writer(),
		reader: db.Reader(),
	}
}

func (r *followRepository) FollowUser(ctx context.Context, followerID, followingID uuid.UUID) error {
	tx, err := r.writer.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin follow transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO follows (follower_id, following_id)
		VALUES ($1, $2)
		ON CONFLICT (follower_id, following_id) DO NOTHING
	`

	tag, err := tx.Exec(ctx, query, followerID, followingID)
	if err != nil {
		return fmt.Errorf("failed to follow user: %w", err)
	}

	// Following is idempotent: a repeated request is a no-op and emits no
	// duplicate event.
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}

	if err := enqueueOutbox(ctx, tx, "user.followed", followingID, models.UserFollowedEvent{
		FollowerID:  followerID.String(),
		FollowingID: followingID.String(),
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit follow transaction: %w", err)
	}
	return nil
}

func (r *followRepository) UnfollowUser(ctx context.Context, followerID, followingID uuid.UUID) error {
	tx, err := r.writer.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin unfollow transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		DELETE FROM follows
		WHERE follower_id = $1 AND following_id = $2
	`

	// A pending request is the "following, waiting for approval" state, so
	// unfollowing has to clear it too; otherwise cancelling a request leaves a
	// row behind that the requests panel would keep showing.
	if _, err := tx.Exec(ctx,
		`DELETE FROM follow_requests WHERE requester_id = $1 AND target_id = $2`,
		followerID, followingID,
	); err != nil {
		return fmt.Errorf("failed to cancel follow request: %w", err)
	}

	tag, err := tx.Exec(ctx, query, followerID, followingID)
	if err != nil {
		return fmt.Errorf("failed to unfollow user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Unfollowing twice is a no-op, not an error.
		return tx.Commit(ctx)
	}

	if err := enqueueOutbox(ctx, tx, "user.unfollowed", followingID, models.UserUnfollowedEvent{
		FollowerID:  followerID.String(),
		FollowingID: followingID.String(),
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit unfollow transaction: %w", err)
	}
	return nil
}

func (r *followRepository) GetFollowers(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT follower_id
		FROM follows
		WHERE following_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.reader.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get followers: %w", err)
	}
	defer rows.Close()

	followers := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan follower id: %w", err)
		}
		followers = append(followers, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating followers: %w", err)
	}

	return followers, nil
}

func (r *followRepository) GetFollowing(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT following_id
		FROM follows
		WHERE follower_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.reader.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get following: %w", err)
	}
	defer rows.Close()

	following := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan following id: %w", err)
		}
		following = append(following, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating following: %w", err)
	}

	return following, nil
}

func (r *followRepository) GetFollowCounts(ctx context.Context, userID uuid.UUID) (*models.FollowCounts, error) {
	query := `
		SELECT 
			(SELECT COUNT(*) FROM follows WHERE following_id = $1) AS followers_count,
			(SELECT COUNT(*) FROM follows WHERE follower_id = $1) AS following_count
	`

	counts := &models.FollowCounts{}
	err := r.reader.QueryRow(ctx, query, userID).Scan(&counts.FollowersCount, &counts.FollowingCount)
	if err != nil {
		return nil, fmt.Errorf("failed to get follow counts: %w", err)
	}

	return counts, nil
}

// $1 viewer, $2 target.
const queryFollowState = `
	SELECT
		EXISTS(SELECT 1 FROM follows WHERE follower_id = $1 AND following_id = $2) AS is_following,
		EXISTS(SELECT 1 FROM follows WHERE follower_id = $2 AND following_id = $1) AS followed_by,
		EXISTS(SELECT 1 FROM follow_requests WHERE requester_id = $1 AND target_id = $2) AS is_requested
`

// GetFollowState answers all three flags in one statement. It reads the primary
// because it drives the follow button, which must reflect the viewer's own last
// action even while a replica lags.
func (r *followRepository) GetFollowState(ctx context.Context, viewerID, targetID uuid.UUID) (*models.FollowState, error) {
	state := &models.FollowState{}
	err := r.writer.QueryRow(ctx, queryFollowState, viewerID, targetID).Scan(
		&state.IsFollowing,
		&state.FollowedBy,
		&state.IsRequested,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to read follow state: %w", err)
	}
	return state, nil
}

// GetFollowRelations is GetFollowState for every id in one round trip, which is
// what keeps the message picker at one query per page instead of three per row.
func (r *followRepository) GetFollowRelations(ctx context.Context, viewerID uuid.UUID, userIDs []uuid.UUID) ([]models.FollowRelation, error) {
	if len(userIDs) == 0 {
		return []models.FollowRelation{}, nil
	}

	query := `
		SELECT
			u.user_id,
			EXISTS(SELECT 1 FROM follows WHERE follower_id = $1 AND following_id = u.user_id) AS is_following,
			EXISTS(SELECT 1 FROM follows WHERE follower_id = u.user_id AND following_id = $1) AS followed_by,
			EXISTS(SELECT 1 FROM follow_requests WHERE requester_id = $1 AND target_id = u.user_id) AS is_requested
		FROM unnest($2::uuid[]) AS u(user_id)
	`

	rows, err := r.writer.Query(ctx, query, viewerID, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to read follow relations: %w", err)
	}
	defer rows.Close()

	relations := make([]models.FollowRelation, 0, len(userIDs))
	for rows.Next() {
		var relation models.FollowRelation
		if err := rows.Scan(
			&relation.UserID,
			&relation.IsFollowing,
			&relation.FollowedBy,
			&relation.IsRequested,
		); err != nil {
			return nil, fmt.Errorf("failed to scan follow relation: %w", err)
		}
		relations = append(relations, relation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating follow relations: %w", err)
	}
	return relations, nil
}

func (r *followRepository) RemoveFollower(ctx context.Context, userID, followerID uuid.UUID) error {
	tx, err := r.writer.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin remove follower transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		DELETE FROM follows
		WHERE following_id = $1 AND follower_id = $2
	`

	tag, err := tx.Exec(ctx, query, userID, followerID)
	if err != nil {
		return fmt.Errorf("failed to remove follower: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}

	if err := enqueueOutbox(ctx, tx, "user.unfollowed", userID, models.UserUnfollowedEvent{
		FollowerID:  followerID.String(),
		FollowingID: userID.String(),
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit remove follower transaction: %w", err)
	}
	return nil
}

// SendFollowRequest records a pending request. Re-sending is a no-op so a
// double tap cannot produce a second row.
func (r *followRepository) SendFollowRequest(ctx context.Context, requesterID, targetID uuid.UUID) error {
	query := `
		INSERT INTO follow_requests (requester_id, target_id)
		VALUES ($1, $2)
		ON CONFLICT (requester_id, target_id) DO NOTHING
	`

	if _, err := r.writer.Exec(ctx, query, requesterID, targetID); err != nil {
		return fmt.Errorf("failed to send follow request: %w", err)
	}
	return nil
}

// CancelFollowRequest withdraws a request the requester no longer wants.
func (r *followRepository) CancelFollowRequest(ctx context.Context, requesterID, targetID uuid.UUID) error {
	query := `
		DELETE FROM follow_requests
		WHERE requester_id = $1 AND target_id = $2
	`

	if _, err := r.writer.Exec(ctx, query, requesterID, targetID); err != nil {
		return fmt.Errorf("failed to cancel follow request: %w", err)
	}
	return nil
}

// AcceptFollowRequest turns a request into a follow. The follow insert and the
// request delete share one transaction so the pair can never diverge, and the
// event is queued only when a new edge was actually created.
func (r *followRepository) AcceptFollowRequest(ctx context.Context, targetID, requesterID uuid.UUID) error {
	tx, err := r.writer.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin accept request transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`DELETE FROM follow_requests WHERE requester_id = $1 AND target_id = $2`,
		requesterID, targetID,
	)
	if err != nil {
		return fmt.Errorf("failed to clear follow request: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrRequestNotFound
	}

	tag, err = tx.Exec(ctx, `
		INSERT INTO follows (follower_id, following_id)
		VALUES ($1, $2)
		ON CONFLICT (follower_id, following_id) DO NOTHING
	`, requesterID, targetID)
	if err != nil {
		return fmt.Errorf("failed to create follow from request: %w", err)
	}

	if tag.RowsAffected() > 0 {
		if err := enqueueOutbox(ctx, tx, "user.followed", targetID, models.UserFollowedEvent{
			FollowerID:  requesterID.String(),
			FollowingID: targetID.String(),
		}); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit accept request transaction: %w", err)
	}
	return nil
}

// RejectFollowRequest discards a request without creating an edge.
func (r *followRepository) RejectFollowRequest(ctx context.Context, targetID, requesterID uuid.UUID) error {
	tag, err := r.writer.Exec(ctx,
		`DELETE FROM follow_requests WHERE requester_id = $1 AND target_id = $2`,
		requesterID, targetID,
	)
	if err != nil {
		return fmt.Errorf("failed to reject follow request: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrRequestNotFound
	}
	return nil
}

// GetFollowRequests lists the people waiting on this user, newest first.
func (r *followRepository) GetFollowRequests(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT requester_id
		FROM follow_requests
		WHERE target_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.reader.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get follow requests: %w", err)
	}
	defer rows.Close()

	requesters := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan requester id: %w", err)
		}
		requesters = append(requesters, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating follow requests: %w", err)
	}
	return requesters, nil
}
