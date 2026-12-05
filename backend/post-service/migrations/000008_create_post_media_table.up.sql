-- The hosted deployment has no object store and no Cloudinary account, so
-- post media lives here: post-service writes the bytes and the gateway serves
-- them back at /media/{id}. Rows are immutable, which is what lets both the
-- gateway and the browser cache a response forever.
CREATE TABLE IF NOT EXISTS post_media (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    content_type VARCHAR(120) NOT NULL,
    size_bytes BIGINT NOT NULL,
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW() NOT NULL
);