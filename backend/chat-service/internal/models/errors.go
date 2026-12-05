package models

import "errors"

var (
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotParticipant is returned when a caller reads or writes a
	// conversation they are not a member of. It is deliberately generic: it
	// must not reveal whether the conversation exists.
	ErrNotParticipant       = errors.New("not a participant in this conversation")
	ErrConversationNotFound = errors.New("conversation not found")
	ErrMessageNotFound      = errors.New("message not found")
	// ErrCannotModerateSelf stops a user from opening a thread with themselves.
	ErrCannotModerateSelf = errors.New("cannot start a conversation with yourself")
	// ErrMessageRequestNotFound covers accept and reject: either the thread is
	// gone, is not the caller's to answer, or was already handled.
	ErrMessageRequestNotFound = errors.New("message request not found")
	// ErrMessageRequestPending blocks the recipient from replying until they
	// accept. The sender may keep writing to their own pending request.
	ErrMessageRequestPending = errors.New("accept the message request before replying")
)
