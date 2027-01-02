package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

type probeRepoStub struct {
	GroupProbeRepository
	config  *GroupProbeConfig
	err     error
	saved   *GroupProbeConfig
	history []*GroupProbeResult
}

func (r *probeRepoStub) GetConfig(context.Context, int64, string) (*GroupProbeConfig, error) {
	return r.config, r.err
}
func (r *probeRepoStub) UpsertConfig(_ context.Context, c *GroupProbeConfig) (*GroupProbeConfig, error) {
	r.saved = c
	return c, nil
}
func (r *probeRepoStub) ListByGroup(context.Context, int64) ([]*GroupProbeConfig, error) {
	return nil, nil
}
func (r *probeRepoStub) ListResults(_ context.Context, _ int64, kind string, _ int) ([]*GroupProbeResult, error) {
	if kind == GroupProbeCandy {
		return r.history, nil
	}
	return nil, nil
}

type probeGroupStub struct{ GroupRepository }

func (*probeGroupStub) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	return &Group{ID: id}, nil
}

func TestGroupProbeFirstSaveWithEmptyScanResult(t *testing.T) {
	repo := &probeRepoStub{config: &GroupProbeConfig{}, err: sql.ErrNoRows}
	svc := &GroupProbeService{repo: repo, groupRepo: &probeGroupStub{}}
	config, err := svc.Configure(context.Background(), 47, GroupProbeCandy, true, 1800, " gpt-4o ")
	if err != nil {
		t.Fatal(err)
	}
	if config.GroupID != 47 || config.ProbeType != GroupProbeCandy || config.ModelID != "gpt-4o" || config.NextRunAt == nil {
		t.Fatalf("invalid first saved config: %+v", config)
	}
}
func TestGroupProbeConfigureDoesNotOverwriteOnReadFailure(t *testing.T) {
	repo := &probeRepoStub{err: errors.New("database unavailable")}
	svc := &GroupProbeService{repo: repo, groupRepo: &probeGroupStub{}}
	if _, err := svc.Configure(context.Background(), 47, GroupProbeCandy, true, 1800, "gpt-4o"); err == nil || repo.saved != nil {
		t.Fatal("unexpected write after failed read")
	}
}
func TestGroupProbeHistoryPreviewPreservesAccountAndOmitsAnswer(t *testing.T) {
	accountID := int64(16)
	now := time.Now()
	repo := &probeRepoStub{history: []*GroupProbeResult{{ID: 9, AccountID: &accountID, AccountName: "account", ModelID: "gpt-4o", Status: "success", ResponseText: "full answer", FinishedAt: now}}}
	svc := &GroupProbeService{repo: repo}
	configs, err := svc.ListConfigs(context.Background(), 47)
	if err != nil {
		t.Fatal(err)
	}
	if len(configs) != 2 || configs[0].LastAccountID == nil || *configs[0].LastAccountID != 16 || len(configs[0].RecentResults) != 1 {
		t.Fatalf("bad preview: %+v", configs)
	}
	if configs[0].RecentResults[0].ResponseText != "" || repo.history[0].ResponseText != "full answer" {
		t.Fatal("preview must omit full answer without mutating history")
	}
}
