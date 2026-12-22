package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func museSnapshot(snapshot json.RawMessage) string {
	if len(snapshot) == 0 {
		return "{}"
	}
	return string(snapshot)
}

func scanVideoProject(row interface{ Scan(...any) error }) (*service.VideoProject, error) {
	project := &service.VideoProject{}
	var shots []byte
	err := row.Scan(&project.ID, &project.Name, &project.Revision, &shots, &project.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrMuseVideoNotFound
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(shots, &project.Shots)
	return project, err
}

func (r *museVideoRepository) ListVideoProjects(ctx context.Context, userID int64) ([]service.VideoProject, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,revision,shots,updated_at FROM video_projects WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	projects := []service.VideoProject{}
	for rows.Next() {
		project, err := scanVideoProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, *project)
	}
	return projects, rows.Err()
}

func (r *museVideoRepository) GetVideoProject(ctx context.Context, userID int64, id string) (*service.VideoProject, error) {
	return scanVideoProject(r.db.QueryRowContext(ctx, `SELECT id,name,revision,shots,updated_at FROM video_projects WHERE id=$1 AND user_id=$2`, id, userID))
}

func (r *museVideoRepository) SaveVideoProject(ctx context.Context, userID int64, project *service.VideoProject) error {
	shots, err := json.Marshal(project.Shots)
	if err != nil {
		return err
	}
	if project.Revision == 0 {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		var count int
		if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(new(int64)); err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM video_projects WHERE user_id=$1`, userID).Scan(&count); err != nil {
			return err
		}
		if count >= 100 {
			return infraerrors.BadRequest("project_limit", "A maximum of 100 projects is supported")
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO video_projects(id,user_id,name,shots) VALUES($1,$2,$3,$4::jsonb) ON CONFLICT DO NOTHING RETURNING revision,updated_at`, project.ID, userID, project.Name, string(shots)).Scan(&project.Revision, &project.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrVideoProjectConflict
		}
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	err = r.db.QueryRowContext(ctx, `UPDATE video_projects SET name=$3,shots=$4::jsonb,revision=revision+1,updated_at=NOW() WHERE id=$1 AND user_id=$2 AND revision=$5 RETURNING revision,updated_at`, project.ID, userID, project.Name, string(shots), project.Revision).Scan(&project.Revision, &project.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrVideoProjectConflict
	}
	return err
}

func (r *museVideoRepository) DeleteVideoProject(ctx context.Context, userID int64, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM video_projects WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

func (r *museVideoRepository) ListVideoAssets(ctx context.Context, userID int64) ([]service.VideoAsset, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,content_type,size_bytes,created_at FROM video_assets WHERE user_id=$1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	assets := []service.VideoAsset{}
	for rows.Next() {
		var asset service.VideoAsset
		if err = rows.Scan(&asset.ID, &asset.Name, &asset.ContentType, &asset.Size, &asset.CreatedAt); err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	return assets, rows.Err()
}

func (r *museVideoRepository) GetVideoAsset(ctx context.Context, userID int64, id string) (*service.VideoAsset, error) {
	asset := &service.VideoAsset{}
	err := r.db.QueryRowContext(ctx, `SELECT id,name,content_type,size_bytes,created_at,content FROM video_assets WHERE id=$1 AND user_id=$2`, id, userID).Scan(&asset.ID, &asset.Name, &asset.ContentType, &asset.Size, &asset.CreatedAt, &asset.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrMuseVideoNotFound
	}
	return asset, err
}

func (r *museVideoRepository) SaveVideoAsset(ctx context.Context, userID int64, asset *service.VideoAsset) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(new(int64)); err != nil {
		return err
	}
	var used int64
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes),0),COUNT(*) FROM video_assets WHERE user_id=$1`, userID).Scan(&used, &count); err != nil {
		return err
	}
	if count >= 100 {
		return infraerrors.BadRequest("asset_limit", "A maximum of 100 reference images is supported")
	}
	if used+int64(asset.Size) > 50<<20 {
		return infraerrors.BadRequest("asset_limit", "Image storage limit reached (50 MB). Delete unused images first.")
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO video_assets(id,user_id,name,content_type,size_bytes,content) VALUES($1,$2,$3,$4,$5,$6) RETURNING created_at`, asset.ID, userID, asset.Name, asset.ContentType, asset.Size, asset.Content).Scan(&asset.CreatedAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *museVideoRepository) DeleteVideoAsset(ctx context.Context, userID int64, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM video_assets WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

func (r *museVideoRepository) ListVideoHistory(ctx context.Context, userID int64, projectID string, limit, offset int) ([]service.VideoHistory, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,api_key_id,project_id,shot_id,request_snapshot,response,reserved_cost,billed_cost,created_at,expires_at FROM muse_video_tasks WHERE user_id=$1 AND ($2='' OR project_id::text=$2) ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, userID, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	history := []service.VideoHistory{}
	for rows.Next() {
		var item service.VideoHistory
		var request, response []byte
		if err = rows.Scan(&item.ID, &item.APIKeyID, &item.ProjectID, &item.ShotID, &request, &response, &item.EstimatedCost, &item.BilledCost, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		item.Request = request
		item.Response = response
		history = append(history, item)
	}
	return history, rows.Err()
}
