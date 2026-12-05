package models

import (
	"time"

	"github.com/google/uuid"
)

type Follow struct {
	FollowerID  uuid.UUID `json:"follower_id"`
	FollowingID uuid.UUID `json:"following_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type FollowCounts struct {
	FollowersCount int `json:"followers_count"`
	FollowingCount int `json:"following_count"`
}

// FollowRequest is a pending request from RequesterID to follow TargetID. It is
// stored apart from follows so no read of the follow graph can mistake it for
// an accepted edge.
type FollowRequest struct {
	RequesterID uuid.UUID `json:"requester_id"`
	TargetID    uuid.UUID `json:"target_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// FollowState is one relationship answered from a viewer's perspective. A
// private account needs all three flags: isFollowing unlocks its content and
// its inbox, followedBy lets the viewer message back, and isRequested drives
// the "Requested" button state instead of a second lookup.
type FollowState struct {
	IsFollowing bool `json:"is_following"`
	FollowedBy  bool `json:"followed_by"`
	IsRequested bool `json:"is_requested"`
}

// FollowRelation is FollowState for one id in a batch.
type FollowRelation struct {
	UserID uuid.UUID
	FollowState
}
