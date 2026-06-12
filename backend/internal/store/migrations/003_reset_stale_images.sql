-- Images fetched before the verified pipeline (Deezer exact-match + Wikipedia
-- music-act validation) could belong to the wrong artist. Clear them all so
-- the next refresh repopulates through the stricter fetcher.
UPDATE trackers
SET image_data = NULL, image_mime = '', image_source = '', image_fetched_at = NULL;
