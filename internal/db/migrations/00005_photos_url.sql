-- Photos uploaded to Cloudinary have a URL; the ones saved on the local disk
-- keep their filename

-- +goose Up
ALTER TABLE photos ADD COLUMN url text;

-- +goose Down
ALTER TABLE photos DROP COLUMN url;
