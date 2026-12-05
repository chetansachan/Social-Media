-- A follow request is a follow that has not been approved yet. It lives in its
-- own table rather than a status column on follows so every existing follower,
-- following, and count query keeps meaning "accepted edge" with no filtering to
-- remember. Accepting a request moves it into follows in one transaction.
CREATE TABLE IF NOT EXISTS follow_requests (
    requester_id UUID NOT NULL,
    target_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (requester_id, target_id)
);

-- "Who is waiting on me?" is the requests panel's only query.
CREATE INDEX IF NOT EXISTS idx_follow_requests_target
    ON follow_requests (target_id, created_at DESC);
