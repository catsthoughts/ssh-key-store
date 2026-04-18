-- Create contours table
CREATE TABLE IF NOT EXISTS contours (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL UNIQUE,
    description TEXT,
    created_by VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

-- Create user_keys table
CREATE TABLE IF NOT EXISTS user_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    contour_id UUID NOT NULL REFERENCES contours(id) ON DELETE CASCADE,
    user_id VARCHAR(255) NOT NULL,
    username VARCHAR(255) NOT NULL,
    public_key TEXT NOT NULL,
    key_name VARCHAR(255),
    fingerprint VARCHAR(255) NOT NULL,
    uploaded_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ,
    UNIQUE(contour_id, user_id, fingerprint)
);

-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_user_keys_contour ON user_keys(contour_id);
CREATE INDEX IF NOT EXISTS idx_user_keys_user ON user_keys(user_id);
CREATE INDEX IF NOT EXISTS idx_key_contour_fp ON user_keys(contour_id, fingerprint);

-- Seed default contours
INSERT INTO contours (name, description, created_by, is_active)
VALUES
  ('production', 'Production environment', 'system', TRUE),
  ('staging',    'Staging environment',    'system', TRUE),
  ('dev',        'Development environment','system', TRUE)
ON CONFLICT (name) DO NOTHING;
