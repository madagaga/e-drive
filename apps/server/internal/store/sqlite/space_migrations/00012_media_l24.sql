-- +goose Up
-- L2.4: embedded previews, Live Photos, similar photos, video codec.
--   codec          video codec as a four-character code (avc1, hvc1, av01...), from the MP4 sample description
--   thumb_preview  1 when the thumbnail was made from a preview embedded in the file (raw, HEIC)
--   phash          64-bit perceptual hash of the picture (stored as a signed integer), NULL until computed
--   live_with      Live Photo pairing: on the still the node uuid of its video, on the video that of its still
ALTER TABLE media ADD COLUMN codec TEXT;
ALTER TABLE media ADD COLUMN thumb_preview INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media ADD COLUMN phash INTEGER;
ALTER TABLE media ADD COLUMN live_with TEXT;

-- Similar photos: the hash is cut into four 16-bit bands. Two hashes at a Hamming distance below 4 share a
-- whole band, below 8 share a band to within one bit, and so on (pigeonhole), so the candidates of a search are
-- found with four index lookups instead of a scan of the table.
CREATE INDEX media_ph0 ON media (((phash >> 0) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph1 ON media (((phash >> 16) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph2 ON media (((phash >> 32) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph3 ON media (((phash >> 48) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_live ON media (live_with) WHERE live_with IS NOT NULL;

-- Rows that were processed before this version lack the new values: process them again (their thumbnails are
-- cached, so it is quick), at the lowest priority. Raw and HEIC files that were unsupported may now work.
UPDATE media SET thumb_status = 'pending', thumb_error = NULL, origin = 'backfill'
 WHERE thumb_status = 'done' OR (thumb_status = 'unsupported' AND thumb_error LIKE 'format:%');

-- +goose Down
DROP INDEX media_live;
DROP INDEX media_ph3;
DROP INDEX media_ph2;
DROP INDEX media_ph1;
DROP INDEX media_ph0;
ALTER TABLE media DROP COLUMN live_with;
ALTER TABLE media DROP COLUMN phash;
ALTER TABLE media DROP COLUMN thumb_preview;
ALTER TABLE media DROP COLUMN codec;
