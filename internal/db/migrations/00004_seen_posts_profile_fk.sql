-- seen_posts.profile_id holds profile ids, but its foreign key referenced
-- users: it only worked because every profile has the id of its user.

-- +goose Up
ALTER TABLE seen_posts DROP CONSTRAINT fk_seen_posts_profile;
DELETE FROM seen_posts WHERE profile_id NOT IN (SELECT id FROM profiles);
ALTER TABLE seen_posts ADD CONSTRAINT fk_seen_posts_profile FOREIGN KEY (profile_id) REFERENCES profiles (id);

-- +goose Down
ALTER TABLE seen_posts DROP CONSTRAINT fk_seen_posts_profile;
DELETE FROM seen_posts WHERE profile_id NOT IN (SELECT id FROM users);
ALTER TABLE seen_posts ADD CONSTRAINT fk_seen_posts_profile FOREIGN KEY (profile_id) REFERENCES users (id);
