-- Enable PostGIS extension if not already enabled (for spatial queries)
CREATE EXTENSION IF NOT EXISTS postgis;

-- Create live stream status enum
CREATE TYPE live_stream_status AS ENUM ('scheduled', 'live', 'ended', 'cancelled');

-- Create live streams table
CREATE TABLE IF NOT EXISTS live_streams (
    id TEXT PRIMARY KEY,
    host_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    
    -- ZegoCloud integration
    stream_id TEXT NOT NULL UNIQUE, -- ZegoCloud stream identifier
    room_id TEXT NOT NULL, -- ZegoCloud room identifier
    
    -- Stream metadata
    title TEXT NOT NULL,
    description TEXT,
    thumbnail_url TEXT,
    
    -- Status and lifecycle
    status live_stream_status NOT NULL DEFAULT 'scheduled',
    scheduled_start_time TIMESTAMP,
    actual_start_time TIMESTAMP,
    end_time TIMESTAMP,
    
    -- Location data for proximity notifications
    location_code TEXT NOT NULL, -- e.g., "NG-LA" for Lagos, Nigeria
    location GEOGRAPHY(POINT, 4326) NOT NULL, -- PostGIS geography column (contains lat/lon)
    
    -- Stream metrics (denormalized for performance)
    viewer_count INTEGER NOT NULL DEFAULT 0,
    peak_viewer_count INTEGER NOT NULL DEFAULT 0,
    total_views INTEGER NOT NULL DEFAULT 0,
    like_count INTEGER NOT NULL DEFAULT 0,
    comment_count INTEGER NOT NULL DEFAULT 0,
    share_count INTEGER NOT NULL DEFAULT 0,
    
    -- Stream settings
    is_public BOOLEAN NOT NULL DEFAULT true,
    allow_comments BOOLEAN NOT NULL DEFAULT true,
    allow_screen_share BOOLEAN NOT NULL DEFAULT false,
    max_viewers INTEGER, -- NULL means unlimited
    
    -- Monetization (for future use)
    is_premium BOOLEAN NOT NULL DEFAULT false,
    ticket_price DECIMAL(10, 2),
    
    -- Metadata
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP
);

-- Create indexes for performance
CREATE INDEX idx_live_streams_host_id ON live_streams(host_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_live_streams_status ON live_streams(status) WHERE deleted_at IS NULL;
CREATE INDEX idx_live_streams_stream_id ON live_streams(stream_id);
CREATE INDEX idx_live_streams_room_id ON live_streams(room_id);
CREATE INDEX idx_live_streams_created_at ON live_streams(created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_live_streams_scheduled_start ON live_streams(scheduled_start_time) WHERE status = 'scheduled' AND deleted_at IS NULL;
CREATE INDEX idx_live_streams_location_code ON live_streams(location_code) WHERE deleted_at IS NULL;

-- Spatial index for proximity queries (10km radius notifications)
CREATE INDEX idx_live_streams_location ON live_streams USING GIST(location) WHERE deleted_at IS NULL AND status = 'live';

-- Composite index for active stream queries
CREATE INDEX idx_live_streams_active ON live_streams(host_id, status, created_at DESC) WHERE deleted_at IS NULL;

-- Create live stream viewers table (lightweight - for analytics and paid streams only)
-- Note: Real-time viewer tracking is handled by ZegoCloud
-- This table stores historical data for analytics and engagement tracking
CREATE TABLE IF NOT EXISTS live_stream_viewers (
    id TEXT PRIMARY KEY,
    stream_id TEXT NOT NULL REFERENCES live_streams(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    
    -- Session tracking (synced periodically from ZegoCloud or on user action)
    joined_at TIMESTAMP NOT NULL DEFAULT NOW(),
    left_at TIMESTAMP,
    watch_duration_seconds INTEGER DEFAULT 0, -- Updated periodically or on leave
    
    -- Engagement metrics
    has_liked BOOLEAN NOT NULL DEFAULT false,
    has_commented BOOLEAN NOT NULL DEFAULT false,
    comment_count INTEGER NOT NULL DEFAULT 0,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    UNIQUE(stream_id, user_id)
);

CREATE INDEX idx_live_stream_viewers_stream_id ON live_stream_viewers(stream_id);
CREATE INDEX idx_live_stream_viewers_user_id ON live_stream_viewers(user_id);
CREATE INDEX idx_live_stream_viewers_stream_user ON live_stream_viewers(stream_id, user_id);

-- Create live stream comments table
-- Comments are persisted for:
-- 1. Replay viewing
-- 2. Moderation and compliance
-- 3. Engagement analytics
-- Note: Real-time chat transmission is handled by ZegoCloud
CREATE TABLE IF NOT EXISTS live_stream_comments (
    id TEXT PRIMARY KEY,
    stream_id TEXT NOT NULL REFERENCES live_streams(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    
    content TEXT NOT NULL,
    
    -- Moderation
    is_pinned BOOLEAN NOT NULL DEFAULT false,
    is_deleted BOOLEAN NOT NULL DEFAULT false,
    deleted_at TIMESTAMP,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_live_stream_comments_stream_id ON live_stream_comments(stream_id, created_at DESC) WHERE is_deleted = false;
CREATE INDEX idx_live_stream_comments_user_id ON live_stream_comments(user_id);

-- Create live stream likes table
-- Likes are application-level social features (similar to post likes)
-- These are not part of ZegoCloud's core streaming functionality
CREATE TABLE IF NOT EXISTS live_stream_likes (
    stream_id TEXT NOT NULL REFERENCES live_streams(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    PRIMARY KEY (stream_id, user_id)
);

CREATE INDEX idx_live_stream_likes_user_id ON live_stream_likes(user_id);

-- Create trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_live_streams_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_live_streams_updated_at
    BEFORE UPDATE ON live_streams
    FOR EACH ROW
    EXECUTE FUNCTION update_live_streams_updated_at();

-- Create trigger to update peak viewer count
CREATE OR REPLACE FUNCTION update_peak_viewer_count()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.viewer_count > NEW.peak_viewer_count THEN
        NEW.peak_viewer_count = NEW.viewer_count;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_peak_viewer_count
    BEFORE UPDATE OF viewer_count ON live_streams
    FOR EACH ROW
    EXECUTE FUNCTION update_peak_viewer_count();
