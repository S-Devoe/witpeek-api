package livestream

import "time"

type GetStreamViewerWebhookPayload struct {
	Type            string      `json:"type"`
	CreatedAt       time.Time   `json:"created_at"`
	CallCID         string      `json:"call_cid"`
	SessionID       string      `json:"session_id"`
	DurationSeconds int         `json:"duration_seconds"`
	Reason          string      `json:"reason"`
	Participant     Participant `json:"participant"`
}

type Participant struct {
	User          ParticipantUser `json:"user"`
	UserSessionID string          `json:"user_session_id"`
	Role          string          `json:"role"`
	JoinedAt      time.Time       `json:"joined_at"`
}

type ParticipantUser struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Image          string    `json:"image"`
	Language       string    `json:"language"`
	Role           string    `json:"role"`
	Teams          []string  `json:"teams"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Banned         bool      `json:"banned"`
	Online         bool      `json:"online"`
	LastActive     time.Time `json:"last_active"`
	BlockedUserIDs []string  `json:"blocked_user_ids"`
	ShadowBanned   bool      `json:"shadow_banned"`
	Invisible      bool      `json:"invisible"`
}

type GetStreamCallSessionEndedWebhookPayload struct {
	Type      string    `json:"type"` // call.session_ended or call.ended
	CreatedAt time.Time `json:"created_at"`
	CallCID   string    `json:"call_cid"`
	SessionID string    `json:"session_id"`
	Call      Call      `json:"call"`
}

type Call struct {
	Type      string            `json:"type"`
	ID        string            `json:"id"`
	CID       string            `json:"cid"`
	CreatedBy StreamCreatorUser `json:"created_by"`

	Recording    bool `json:"recording"`
	Transcribing bool `json:"transcribing"`
	Captioning   bool `json:"captioning"`
	Translating  bool `json:"translating"`
	Backstage    bool `json:"backstage"`

	Settings   Settings   `json:"settings"`
	Ingress    Ingress    `json:"ingress"`
	Session    Session    `json:"session"`
	Egress     Egress     `json:"egress"`
	Thumbnails Thumbnails `json:"thumbnails"`

	JoinAheadTimeSeconds int    `json:"join_ahead_time_seconds"`
	RoutingNumber        string `json:"routing_number"`
}

type StreamCreatorUser struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Image        string    `json:"image"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Banned       bool      `json:"banned"`
	Online       bool      `json:"online"`
	LastActive   time.Time `json:"last_active"`
	ShadowBanned bool      `json:"shadow_banned"`
	Invisible    bool      `json:"invisible"`
}

type Settings struct {
	Audio         AudioSettings         `json:"audio"`
	Video         VideoSettings         `json:"video"`
	Broadcasting  BroadcastingSettings  `json:"broadcasting"`
	Screensharing ScreenSharingSettings `json:"screensharing"`
	Transcription TranscriptionSettings `json:"transcription"`
	Session       SessionSettings       `json:"session"`
}

type AudioSettings struct {
	MicDefaultOn      bool `json:"mic_default_on"`
	SpeakerDefaultOn  bool `json:"speaker_default_on"`
	HifiAudioEnabled  bool `json:"hifi_audio_enabled"`
	NoiseCancellation struct {
		Mode string `json:"mode"`
	} `json:"noise_cancellation"`
}

type VideoSettings struct {
	Enabled          bool       `json:"enabled"`
	CameraDefaultOn  bool       `json:"camera_default_on"`
	CameraFacing     string     `json:"camera_facing"`
	TargetResolution Resolution `json:"target_resolution"`
}

type BroadcastingSettings struct {
	Enabled bool `json:"enabled"`
	HLS     struct {
		Enabled       bool     `json:"enabled"`
		QualityTracks []string `json:"quality_tracks"`
		Layout        struct {
			Name string `json:"name"`
		} `json:"layout"`
	} `json:"hls"`
	RTMP struct {
		Enabled bool   `json:"enabled"`
		Quality string `json:"quality"`
		Layout  struct {
			Name string `json:"name"`
		} `json:"layout"`
	} `json:"rtmp"`
}

type ScreenSharingSettings struct {
	Enabled          bool       `json:"enabled"`
	TargetResolution Resolution `json:"target_resolution"`
}

type TranscriptionSettings struct {
	Mode      string   `json:"mode"`
	Languages []string `json:"languages"`
	Language  string   `json:"language"`
}

type SessionSettings struct {
	InactivityTimeoutSeconds int `json:"inactivity_timeout_seconds"`
}

type Resolution struct {
	Width   int `json:"width"`
	Height  int `json:"height"`
	Bitrate int `json:"bitrate"`
}

type Ingress struct {
	RTMP struct {
		Address string `json:"address"`
	} `json:"rtmp"`
	Whip struct {
		Address string `json:"address"`
	} `json:"whip"`
	SRT struct {
		Address string `json:"address"`
	} `json:"srt"`
}

type Session struct {
	ID                        string    `json:"id"`
	StartedAt                 time.Time `json:"started_at"`
	EndedAt                   time.Time `json:"ended_at"`
	LiveStartedAt             time.Time `json:"live_started_at"`
	LiveEndedAt               time.Time `json:"live_ended_at"`
	AnonymousParticipantCount int       `json:"anonymous_participant_count"`
}

type Egress struct {
	Broadcasting bool `json:"broadcasting"`
}

type Thumbnails struct {
	ImageURL string `json:"image_url"`
}
