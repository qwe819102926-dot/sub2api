package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type workbenchOwnerStore struct {
	MuseVideoRepository
	owner       int64
	project     VideoProject
	asset       VideoAsset
	secondAsset VideoAsset
}

func (s workbenchOwnerStore) GetVideoProject(_ context.Context, owner int64, id string) (*VideoProject, error) {
	if owner != s.owner || id != s.project.ID {
		return nil, ErrMuseVideoNotFound
	}
	return &s.project, nil
}
func (s workbenchOwnerStore) GetVideoAsset(_ context.Context, owner int64, id string) (*VideoAsset, error) {
	if owner == s.owner && id == s.secondAsset.ID && id != "" {
		return &s.secondAsset, nil
	}
	if owner != s.owner || id != s.asset.ID {
		return nil, ErrMuseVideoNotFound
	}
	return &s.asset, nil
}

func TestVideoWorkbenchMultipleReferences(t *testing.T) {
	first := VideoAsset{ID: uuid.NewString(), ContentType: "image/png", Content: []byte("first")}
	second := VideoAsset{ID: uuid.NewString(), ContentType: "image/jpeg", Content: []byte("second")}
	s := MuseVideoService{store: workbenchOwnerStore{owner: 1, asset: first, secondAsset: second}}
	body, err := json.Marshal(map[string]any{"model": MuseVideoModel, "prompt": "two characters", "asset_ids": []string{first.ID, second.ID}})
	require.NoError(t, err)
	req, err := ParseMuseVideoRequest(body)
	require.NoError(t, err)
	payload, prepared, err := s.PrepareWorkbenchRequest(context.Background(), &APIKey{UserID: 1}, body, req, "", "")
	require.NoError(t, err)
	var output struct {
		Images []string `json:"images"`
	}
	require.NoError(t, json.Unmarshal(payload, &output))
	require.Len(t, output.Images, 2)
	require.Contains(t, output.Images[0], "data:image/png;base64,")
	require.Contains(t, output.Images[1], "data:image/jpeg;base64,")
	require.NotContains(t, string(prepared.Snapshot), "base64")
	_, _, err = s.PrepareWorkbenchRequest(context.Background(), &APIKey{UserID: 2}, body, req, "", "")
	require.ErrorIs(t, err, ErrMuseVideoNotFound)
	ids := make([]string, 11)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	_, err = normalizeVideoAssetIDs("", ids)
	require.Error(t, err)
}

func TestVideoWorkbenchPrivateAssetAndSnapshot(t *testing.T) {
	shot := VideoShot{ID: uuid.NewString(), Name: "Opening", Prompt: "paper boat", Duration: 6, AspectRatio: "16:9", Resolution: "720p"}
	project := VideoProject{ID: uuid.NewString(), Name: "Film", Shots: []VideoShot{shot}}
	store := workbenchOwnerStore{owner: 1, project: project, asset: VideoAsset{ID: uuid.NewString(), ContentType: "image/png", Content: []byte("image bytes")}}
	service := MuseVideoService{store: store}
	body, _ := json.Marshal(map[string]any{"model": MuseVideoModel, "prompt": shot.Prompt, "duration": 6, "asset_id": store.asset.ID})
	req, err := ParseMuseVideoRequest(body)
	require.NoError(t, err)
	payload, prepared, err := service.PrepareWorkbenchRequest(context.Background(), &APIKey{UserID: 1}, body, req, project.ID, shot.ID)
	require.NoError(t, err)
	require.Contains(t, string(payload), "data:image/png;base64,")
	require.NotContains(t, string(payload), "asset_id")
	require.Contains(t, string(prepared.Snapshot), store.asset.ID)
	require.NotContains(t, string(prepared.Snapshot), "base64")
	require.Equal(t, project.ID, *prepared.ProjectID)
	require.Equal(t, shot.ID, *prepared.ShotID)
	_, _, err = service.PrepareWorkbenchRequest(context.Background(), &APIKey{UserID: 2}, body, req, project.ID, shot.ID)
	require.ErrorIs(t, err, ErrMuseVideoNotFound)
	_, _, err = service.PrepareWorkbenchRequest(context.Background(), &APIKey{UserID: 2}, body, req, "", "")
	require.ErrorIs(t, err, ErrMuseVideoNotFound)
}

func TestVideoWorkbenchRejectsDuplicateShotIDs(t *testing.T) {
	shot := VideoShot{ID: uuid.NewString(), Name: "Opening", Duration: 6, AspectRatio: "16:9", Resolution: "720p"}
	project := VideoProject{ID: uuid.NewString(), Name: "Film", Shots: []VideoShot{shot}}
	require.NoError(t, ValidateVideoProject(&project))
	project.Shots = append(project.Shots, shot)
	require.Error(t, ValidateVideoProject(&project))
	project.Shots = project.Shots[:1]
	project.Shots[0].Duration = 31
	require.Error(t, ValidateVideoProject(&project))
}
