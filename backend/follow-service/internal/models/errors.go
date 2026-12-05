package models

import "errors"

var (
	ErrCannotFollowSelf = errors.New("cannot follow yourself")
	ErrAlreadyFollowing = errors.New("already following this user")
	ErrRelationNotFound = errors.New("follow relationship not found")
	// ErrRequestNotFound means the target has no pending request from that
	// requester: it was already accepted, rejected, or never sent.
	ErrRequestNotFound = errors.New("follow request not found")
	ErrInvalidID       = errors.New("invalid user id format")
)
