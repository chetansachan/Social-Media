-- A message request is a conversation that exists but is not in the
-- recipient's inbox yet. Keeping the state on the thread instead of a second
-- table means accepting is one UPDATE and the messages the sender already
-- wrote stay exactly where they are.
ALTER TABLE conversations
    ADD COLUMN IF NOT EXISTS request_status VARCHAR(16) NOT NULL DEFAULT 'ACCEPTED',
    ADD COLUMN IF NOT EXISTS requested_by UUID;

ALTER TABLE conversations
    ADD CONSTRAINT conversations_request_status_check
        CHECK (request_status IN ('ACCEPTED', 'REQUESTED'));

-- A pending thread must name who asked, and an accepted one must not, so the
-- two columns can never disagree about where a thread belongs.
ALTER TABLE conversations
    ADD CONSTRAINT conversations_requested_by_check
        CHECK ((request_status = 'REQUESTED') = (requested_by IS NOT NULL));

-- The Requests tab is "my pending incoming threads, newest first".
CREATE INDEX IF NOT EXISTS idx_conversations_pending_requests
    ON conversations (created_at DESC)
    WHERE request_status = 'REQUESTED';