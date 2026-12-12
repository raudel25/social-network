-- Indexes for the feed (follows, seen posts) and for the lists of posts,
-- reactions and messages

-- +goose Up
CREATE INDEX IF NOT EXISTS idx_follows_follower_followed ON follows (follower_profile_id, followed_profile_id);
CREATE INDEX IF NOT EXISTS idx_follows_followed_profile_id ON follows (followed_profile_id);
CREATE INDEX IF NOT EXISTS idx_seen_posts_profile_post ON seen_posts (profile_id, post_id);
CREATE INDEX IF NOT EXISTS idx_reactions_post_profile ON reactions (post_id, profile_id);
CREATE INDEX IF NOT EXISTS idx_messages_post_id ON messages (post_id);
CREATE INDEX IF NOT EXISTS idx_posts_profile_id ON posts (profile_id);
CREATE INDEX IF NOT EXISTS idx_posts_re_post_id ON posts (re_post_id);

-- +goose Down
DROP INDEX idx_follows_follower_followed, idx_follows_followed_profile_id,
    idx_seen_posts_profile_post, idx_reactions_post_profile, idx_messages_post_id,
    idx_posts_profile_id, idx_posts_re_post_id;
