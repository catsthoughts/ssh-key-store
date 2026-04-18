-- Drop indexes first
DROP INDEX IF EXISTS idx_key_contour_fp;
DROP INDEX IF EXISTS idx_user_keys_user;
DROP INDEX IF EXISTS idx_user_keys_contour;

-- Drop tables
DROP TABLE IF EXISTS user_keys CASCADE;
DROP TABLE IF EXISTS contours CASCADE;
