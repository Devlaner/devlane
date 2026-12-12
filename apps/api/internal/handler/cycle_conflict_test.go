package handler_test

import (
	"net/http"
	"testing"

	"github.com/Devlaner/devlane/api/internal/model"
	"github.com/Devlaner/devlane/api/internal/testutil"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Let a second request commit after the first one reads its cycle but before
// it writes. Both requests use the real router and database, without sleeps.
func afterCycleRead(t *testing.T, ts *testutil.TestServer, write func()) {
	t.Helper()
	const hook = "test:after_cycle_read"
	queries := ts.DB.Callback().Query()
	ran := false
	require.NoError(t, queries.After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.Cycle); ok && !ran {
			ran = true
			write()
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, queries.Remove(hook))
		require.True(t, ran)
	})
}

func TestCycle_EditCannotUndoConcurrentCompletion(t *testing.T) {
	ts := testutil.NewTestServer(t)
	w := testutil.SeedWorld(t, ts.DB)
	cy := testutil.CreateCycle(t, ts.DB, w.Project.ID, w.Workspace.ID, w.User.ID)
	url := cycleBase(w.Workspace.Slug, w.Project.ID.String()) + cy.ID.String() + "/"

	afterCycleRead(t, ts, func() {
		done := ts.POST(url+"transfer-issues/", nil, w.Session)
		require.Equal(t, http.StatusOK, done.Code, "body=%s", done.Body.String())
	})
	edit := ts.PATCH(url, map[string]any{"start_date": "2026-01-01"}, w.Session)
	require.Equal(t, http.StatusConflict, edit.Code, "body=%s", edit.Body.String())

	current := testutil.DecodeJSON[model.Cycle](t, ts.GET(url, w.Session))
	require.Equal(t, "completed", current.Status)
	require.NotEmpty(t, current.ProgressSnapshot["completed_at"])
	require.Nil(t, current.StartDate)
	require.Equal(t, cy.Version+1, current.Version)

	// Retrying with the latest cycle keeps the completion and advances the version.
	retry := ts.PATCH(url, map[string]any{"start_date": "2026-01-01"}, w.Session)
	require.Equal(t, http.StatusOK, retry.Code, "body=%s", retry.Body.String())
	updated := testutil.DecodeJSON[model.Cycle](t, retry)
	require.Equal(t, current.ProgressSnapshot, updated.ProgressSnapshot)
	require.NotNil(t, updated.StartDate)
	require.Equal(t, current.Version+1, updated.Version)
}

func TestCycle_StaleCompletionDoesNotTransferIssues(t *testing.T) {
	ts := testutil.NewTestServer(t)
	w := testutil.SeedWorld(t, ts.DB)
	source := testutil.CreateCycle(t, ts.DB, w.Project.ID, w.Workspace.ID, w.User.ID)
	target := testutil.CreateCycle(t, ts.DB, w.Project.ID, w.Workspace.ID, w.User.ID)
	issue := testutil.CreateIssue(t, ts.DB, w.Project.ID, w.Workspace.ID, w.User.ID)
	url := cycleBase(w.Workspace.Slug, w.Project.ID.String()) + source.ID.String() + "/"
	add := ts.POST(url+"issues/", map[string]any{"issue_id": issue.ID}, w.Session)
	require.Equal(t, http.StatusNoContent, add.Code)

	afterCycleRead(t, ts, func() {
		edit := ts.PATCH(url, map[string]any{"name": "Revised"}, w.Session)
		require.Equal(t, http.StatusOK, edit.Code, "body=%s", edit.Body.String())
	})
	done := ts.POST(url+"transfer-issues/", map[string]any{"target_cycle_id": target.ID}, w.Session)
	require.Equal(t, http.StatusConflict, done.Code, "body=%s", done.Body.String())

	current := testutil.DecodeJSON[model.Cycle](t, ts.GET(url, w.Session))
	require.Equal(t, "Revised", current.Name)
	require.Equal(t, source.Version+1, current.Version)
	require.Empty(t, current.ProgressSnapshot)
	require.Equal(t, []string{issue.ID.String()}, cycleIssueIDs(t, ts, url+"issues/", w.Session))
}
