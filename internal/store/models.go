package store

import "time"

type ValueItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type SocialLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type Profile struct {
	ID           int
	Name         string
	Tagline      string
	Location     string
	Availability string
	HeroIntro    string
	BioMD        string
	Values       []ValueItem
	PortraitPath string
	ResumePath   string
	Links        []SocialLink
	UpdatedAt    time.Time
}

type Project struct {
	ID             int64
	Slug           string
	Title          string
	Role           string
	Timeframe      string
	Summary        string
	BodyMD         string
	CoverImagePath string
	Tags           []string
	RepoURL        string
	LiveURL        string
	Featured       bool
	Published      bool
	SortOrder      int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type PageSection struct {
	ID        int64
	Slug      string
	Kind      string // hero, impact, about, experience, skills, projects, writing, speaking, testimonials, contact, custom
	NavLabel  string
	Title     string
	Subtitle  string
	BodyMD    string
	Enabled   bool
	ShowInNav bool
	SortOrder int
	UpdatedAt time.Time
}

type ImpactMetric struct {
	ID        int64
	Value     string
	Label     string
	Detail    string
	SortOrder int
}

type TimelineItem struct {
	ID           int64
	Category     string // experience, education
	Title        string
	Organization string
	Location     string
	Timeframe    string
	HighlightsMD string
	SortOrder    int
}

type SkillGroup struct {
	ID        int64
	Name      string
	Skills    []string
	SortOrder int
}

type Credential struct {
	ID        int64
	Title     string
	Issuer    string
	Timeframe string
	URL       string
	SortOrder int
}

type WritingPost struct {
	ID            int64
	Slug          string
	Title         string
	Category      string
	PublishedDate string
	Summary       string
	BodyMD        string
	ExternalURL   string
	Published     bool
	SortOrder     int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type SpeakingItem struct {
	ID           int64
	Title        string
	Organization string
	Badge        string
	Location     string
	Timeframe    string
	Summary      string
	URL          string
	SortOrder    int
}

type Testimonial struct {
	ID         int64
	Quote      string
	AuthorName string
	AuthorRole string
	SortOrder  int
}

type ContactMessage struct {
	ID        int64
	Name      string
	Email     string
	Subject   string
	Message   string
	Status    string // unread, read, archived
	IPHash    string
	CreatedAt time.Time
}

type MessageCounts struct {
	All      int
	Unread   int
	Read     int
	Archived int
}

type Session struct {
	TokenHash string
	CSRFToken string
	ExpiresAt time.Time
	CreatedAt time.Time
}

type UploadedFile struct {
	Filename  string
	MIMEType  string
	Data      []byte
	SizeBytes int
	SHA256    string
	CreatedAt time.Time
}
