-- The schema GORM's AutoMigrate created before this project had migrations.
-- Databases created that way (production) already have it, so this migration
-- does nothing on them; it only builds it on new databases.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('public.users') IS NOT NULL THEN
        RETURN;
    END IF;

    CREATE TABLE users (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        username text CONSTRAINT uni_users_username UNIQUE,
        email text CONSTRAINT uni_users_email UNIQUE,
        password text
    );
    CREATE INDEX idx_users_deleted_at ON users (deleted_at);

    CREATE TABLE profiles (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        name text,
        user_id bigint CONSTRAINT fk_profiles_user REFERENCES users (id),
        profile_photo_id bigint,
        banner_photo_id bigint,
        rich_text jsonb
    );
    CREATE INDEX idx_profiles_deleted_at ON profiles (deleted_at);

    CREATE TABLE photos (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        filename text
    );
    CREATE INDEX idx_photos_deleted_at ON photos (deleted_at);

    CREATE TABLE follows (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        follower_profile_id bigint CONSTRAINT fk_profiles_follows REFERENCES profiles (id),
        followed_profile_id bigint CONSTRAINT fk_profiles_followed_by REFERENCES profiles (id)
    );
    CREATE INDEX idx_follows_deleted_at ON follows (deleted_at);

    CREATE TABLE posts (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        profile_id bigint CONSTRAINT fk_posts_profile REFERENCES profiles (id),
        photo_id bigint,
        rich_text jsonb,
        re_post_id bigint CONSTRAINT fk_posts_re_post REFERENCES posts (id) ON UPDATE CASCADE ON DELETE CASCADE,
        cant_messages bigint,
        cant_reactions bigint,
        cant_re_posts bigint
    );
    CREATE INDEX idx_posts_deleted_at ON posts (deleted_at);

    CREATE TABLE messages (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        profile_id bigint CONSTRAINT fk_messages_profile REFERENCES profiles (id),
        rich_text jsonb,
        post_id bigint CONSTRAINT fk_posts_messages REFERENCES posts (id)
    );
    CREATE INDEX idx_messages_deleted_at ON messages (deleted_at);

    CREATE TABLE reactions (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        profile_id bigint CONSTRAINT fk_reactions_profile REFERENCES profiles (id),
        post_id bigint CONSTRAINT fk_posts_reactions REFERENCES posts (id)
    );
    CREATE INDEX idx_reactions_deleted_at ON reactions (deleted_at);

    -- profile_id references users by mistake; 00004 fixes it
    CREATE TABLE seen_posts (
        id bigserial PRIMARY KEY,
        created_at timestamp with time zone,
        updated_at timestamp with time zone,
        deleted_at timestamp with time zone,
        profile_id bigint CONSTRAINT fk_seen_posts_profile REFERENCES users (id),
        post_id bigint CONSTRAINT fk_posts_seen REFERENCES posts (id)
    );
    CREATE INDEX idx_seen_posts_deleted_at ON seen_posts (deleted_at);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE seen_posts, reactions, messages, posts, follows, photos, profiles, users;
