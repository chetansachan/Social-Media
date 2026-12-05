DROP INDEX IF EXISTS idx_conversations_pending_requests;

ALTER TABLE conversations DROP CONSTRAINT IF EXISTS conversations_requested_by_check;
ALTER TABLE conversations DROP CONSTRAINT IF EXISTS conversations_request_status_check;

ALTER TABLE conversations
    DROP COLUMN IF EXISTS requested_by,
    DROP COLUMN IF EXISTS request_status;