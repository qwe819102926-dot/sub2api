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
	owner   int64
	project VideoProject
	asset   VideoAsset
}

func (s workbenchOwnerStore) GetVideoProject(_ context.Context, owner int64, id string) (*VideoProject, error) {
	if owner != s.owner || id != s.project.ID {
		return nil, ErrMuseVideoNotFound
	}
	return &s.project, nil
}
func (s workbenchOwnerStore) GetVideoAsset(_ context.Context, owner int64, id string) (*VideoAsset, error) {
	if owner != s.owner || id != s.asset.ID {
		return nil, ErrMuseVideoNotFound
	}
	return &s.asset, nil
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
