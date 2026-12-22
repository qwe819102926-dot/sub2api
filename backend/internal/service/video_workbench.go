package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

var ErrVideoProjectConflict = infraerrors.Conflict("project_conflict", "Project changed in another session. Reload before saving.")

type VideoShot struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Prompt      string `json:"prompt"`
	Duration    int    `json:"duration"`
	AspectRatio string `json:"aspect_ratio"`
	Resolution  string `json:"resolution"`
	AssetID     string `json:"asset_id,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

type VideoProject struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Revision  int         `json:"revision"`
	Shots     []VideoShot `json:"shots"`
	UpdatedAt time.Time   `json:"updated_at"`
}

type VideoAsset struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
	Content     []byte    `json:"-"`
}

type VideoHistory struct {
	ID            string          `json:"id"`
	APIKeyID      int64           `json:"api_key_id"`
	ProjectID     *string         `json:"project_id"`
	ShotID        *string         `json:"shot_id"`
	Request       json.RawMessage `json:"request"`
	Response      json.RawMessage `json:"response"`
	EstimatedCost float64         `json:"estimated_cost"`
	BilledCost    *float64        `json:"billed_cost"`
	CreatedAt     time.Time       `json:"created_at"`
	ExpiresAt     time.Time       `json:"expires_at"`
}

type VideoWorkbenchRepository interface {
	ListVideoProjects(context.Context, int64) ([]VideoProject, error)
	GetVideoProject(context.Context, int64, string) (*VideoProject, error)
	SaveVideoProject(context.Context, int64, *VideoProject) error
	DeleteVideoProject(context.Context, int64, string) error
	ListVideoAssets(context.Context, int64) ([]VideoAsset, error)
	GetVideoAsset(context.Context, int64, string) (*VideoAsset, error)
	SaveVideoAsset(context.Context, int64, *VideoAsset) error
	DeleteVideoAsset(context.Context, int64, string) error
	ListVideoHistory(context.Context, int64, string, int, int) ([]VideoHistory, error)
}

func (s *MuseVideoService) WorkbenchRepository() VideoWorkbenchRepository { return s.store }

func ValidateVideoProject(project *VideoProject) error {
	if _, err := uuid.Parse(project.ID); err != nil {
		return infraerrors.BadRequest("invalid_project", "Invalid project ID")
	}
	project.Name = strings.TrimSpace(project.Name)
	if project.Name == "" || len(project.Name) > 200 || len(project.Shots) > 100 || project.Revision < 0 {
		return infraerrors.BadRequest("invalid_project", "Use a project name and at most 100 shots")
	}
	seen := map[string]bool{}
	for _, shot := range project.Shots {
		if _, err := uuid.Parse(shot.ID); err != nil || seen[shot.ID] {
			return infraerrors.BadRequest("invalid_shot", "Invalid or duplicate shot ID")
		}
		seen[shot.ID] = true
		if len(shot.Name) > 200 || len(shot.Prompt) > 20000 || shot.Duration < 4 || shot.Duration > 30 || (shot.Resolution != "720p" && shot.Resolution != "1080p") {
			return infraerrors.BadRequest("invalid_shot", "Invalid shot parameters")
		}
		switch shot.AspectRatio {
		case "16:9", "9:16", "1:1", "4:3", "3:4", "21:9":
		default:
			return infraerrors.BadRequest("invalid_shot", "Invalid aspect ratio")
		}
		if shot.AssetID != "" {
			if _, err := uuid.Parse(shot.AssetID); err != nil {
				return infraerrors.BadRequest("invalid_asset", "Invalid asset ID")
			}
		}
		if len(shot.ImageURL) > 2048 || (shot.ImageURL != "" && !strings.HasPrefix(shot.ImageURL, "https://")) {
			return infraerrors.BadRequest("invalid_asset", "Use an HTTPS image URL")
		}
	}
	if project.Shots == nil {
		project.Shots = []VideoShot{}
	}
	return nil
}

// PrepareWorkbenchRequest binds project metadata and private image bytes to the authenticated owner.
func (s *MuseVideoService) PrepareWorkbenchRequest(ctx context.Context, key *APIKey, body []byte, req MuseVideoRequest, projectID, shotID string) ([]byte, MuseVideoRequest, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, req, err
	}
	var assetID string
	if raw, ok := payload["asset_id"]; ok {
		if err := json.Unmarshal(raw, &assetID); err != nil {
			return nil, req, infraerrors.BadRequest("invalid_asset", "Invalid asset ID")
		}
		delete(payload, "asset_id")
	}
	if projectID != "" || shotID != "" {
		if _, err := uuid.Parse(projectID); err != nil {
			return nil, req, ErrMuseVideoNotFound
		}
		project, err := s.store.GetVideoProject(ctx, key.UserID, projectID)
		if err != nil {
			return nil, req, err
		}
		found := false
		for _, shot := range project.Shots {
			if shot.ID == shotID {
				found = true
				break
			}
		}
		if !found {
			return nil, req, ErrMuseVideoNotFound
		}
		req.ProjectID = &projectID
		req.ShotID = &shotID
	}
	snapshot := map[string]any{"prompt": req.Prompt, "duration": req.Duration, "aspect_ratio": req.AspectRatio, "resolution": req.Resolution}
	var imageURL string
	_ = json.Unmarshal(payload["image_url"], &imageURL)
	if strings.HasPrefix(imageURL, "https://") {
		snapshot["image_url"] = imageURL
	}
	if assetID != "" {
		if _, err := uuid.Parse(assetID); err != nil {
			return nil, req, ErrMuseVideoNotFound
		}
		asset, err := s.store.GetVideoAsset(ctx, key.UserID, assetID)
		if err != nil {
			return nil, req, err
		}
		for _, field := range []string{"image", "image_url", "reference_image", "images"} {
			delete(payload, field)
		}
		payload["image_url"], _ = json.Marshal("data:" + asset.ContentType + ";base64," + base64.StdEncoding.EncodeToString(asset.Content))
		snapshot["asset_id"] = assetID
	}
	req.Snapshot, _ = json.Marshal(snapshot)
	body, err := json.Marshal(payload)
	return body, req, err
}

func (s *MuseVideoService) EstimateVideo(ctx context.Context, userID, keyID int64) (map[string]float64, error) {
	key, err := s.keys.GetByID(ctx, keyID)
	if err != nil {
		return nil, err
	}
	if key.UserID != userID || key.Group == nil || key.Group.Platform != PlatformMuse {
		return nil, ErrMuseVideoNotFound
	}
	key, err = s.keys.GetByKey(ctx, key.Key)
	if err != nil {
		return nil, err
	}
	rate := resolveVideoRateMultiplier(key, s.gateway.ResolveUserGroupRateMultiplier(ctx, userID, key.Group.ID, key.Group.RateMultiplier))
	prices := map[string]float64{}
	for _, resolution := range []string{"720p", "1080p"} {
		price := musePricePerSecond
		if custom := key.Group.GetVideoPriceForModel(MuseVideoModel, resolution); custom != nil {
			price = *custom
		}
		prices[resolution] = QuantizeUsageBillingAmount(price * rate)
		if s.gateway.cfg.RunMode == config.RunModeSimple {
			prices[resolution] = 0
		}
	}
	return prices, nil
}
