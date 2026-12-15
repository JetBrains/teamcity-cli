package job_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/JetBrains/teamcity-cli/api"
	"github.com/JetBrains/teamcity-cli/internal/cmdtest"
)

const testJob = "TestProject_Build"

func TestJobList(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)
	f := ts.Factory

	cmdtest.RunCmdWithFactory(T, f, "job", "list", "--limit", "5")
	cmdtest.RunCmdWithFactory(T, f, "job", "list", "--project", "TestProject")
	cmdtest.RunCmdWithFactory(T, f, "job", "list", "--json", "--limit", "2")
}

// TestJobListLimitZero guards the post-filter bug where `--limit 0` sliced the result to [:0] instead of fetching all.
func TestJobListLimitZero(T *testing.T) {
	ts := cmdtest.NewTestServer(T)
	ts.Handle("GET /app/rest/buildTypes", func(w http.ResponseWriter, r *http.Request) {
		cmdtest.JSON(w, api.BuildTypeList{
			Count: 3,
			BuildTypes: []api.BuildType{
				{ID: "P_A", Name: "A", ProjectID: "P"},
				{ID: "P_B", Name: "B", ProjectID: "P"},
				{ID: "P_C", Name: "C", ProjectID: "P"},
			},
		})
	})

	out := cmdtest.CaptureOutput(T, ts.Factory, "job", "list", "--limit", "0", "--json")
	var list api.BuildTypeList
	require.NoError(T, json.Unmarshal([]byte(out), &list))
	assert.Equal(T, 3, list.Count)
}

func TestJobView(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)
	f := ts.Factory

	cmdtest.RunCmdWithFactory(T, f, "job", "view", testJob)
	cmdtest.RunCmdWithFactory(T, f, "job", "view", testJob, "--json")
}

func TestJobViewWeb(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)

	out := cmdtest.CaptureOutput(T, ts.Factory, "job", "view", testJob, "--web")
	want := ts.URL + "/viewType.html?buildTypeId=" + testJob
	if !strings.Contains(out, want) {
		T.Fatalf("--web output = %q, want it to contain %q", out, want)
	}
}

func TestJobPauseResume(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)
	f := ts.Factory

	cmdtest.RunCmdWithFactory(T, f, "job", "pause", testJob)
	cmdtest.RunCmdWithFactory(T, f, "job", "resume", testJob)
}

func TestJobParam(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)
	f := ts.Factory

	paramName := "TC_CLI_JOB_TEST"

	cmdtest.RunCmdWithFactory(T, f, "job", "param", "list", testJob)
	cmdtest.RunCmdWithFactory(T, f, "job", "param", "set", testJob, paramName, "test_value")
	cmdtest.RunCmdWithFactory(T, f, "job", "param", "get", testJob, paramName)
	cmdtest.RunCmdWithFactory(T, f, "job", "param", "delete", testJob, paramName)
}

func TestJobTree(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)

	cmdtest.RunCmdWithFactory(T, ts.Factory, "job", "tree", testJob)
}

func TestJobTreeWithDeps(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)

	ts.Handle("GET /app/rest/buildTypes/id:Deploy/snapshot-dependencies", func(w http.ResponseWriter, r *http.Request) {
		cmdtest.JSON(w, api.SnapshotDependencyList{
			Count: 1,
			SnapshotDependency: []api.SnapshotDependency{
				{ID: "dep1", SourceBuildType: &api.BuildType{ID: "Build", Name: "Build", ProjectID: "MyProject"}},
			},
		})
	})

	ts.Handle("GET /app/rest/buildTypes/id:Build/snapshot-dependencies", func(w http.ResponseWriter, r *http.Request) {
		cmdtest.JSON(w, api.SnapshotDependencyList{
			Count: 1,
			SnapshotDependency: []api.SnapshotDependency{
				{ID: "dep2", SourceBuildType: &api.BuildType{ID: "Compile", Name: "Compile", ProjectID: "MyProject"}},
			},
		})
	})

	ts.Handle("GET /app/rest/buildTypes/id:Deploy", func(w http.ResponseWriter, r *http.Request) {
		cmdtest.JSON(w, api.BuildType{ID: "Deploy", Name: "Deploy", ProjectID: "MyProject"})
	})

	cmdtest.RunCmdWithFactory(T, ts.Factory, "job", "tree", "Deploy")
}

// projectId is fetched internally for pipeline filtering but must not leak into --json=id,name.
func TestJobListJSONFieldsOmitInternalProjectID(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)
	// Field-honoring fake: projectId is only returned when the CLI asks for it.
	ts.Handle("GET /app/rest/buildTypes", func(w http.ResponseWriter, r *http.Request) {
		bt := `{"id":"TestProject_Build","name":"Build"}`
		if strings.Contains(r.URL.Query().Get("fields"), "projectId") {
			bt = `{"id":"TestProject_Build","name":"Build","projectId":"TestProject"}`
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"buildType":[` + bt + `]}`))
	})
	out := cmdtest.CaptureOutput(t, ts.Factory, "job", "list", "--json=id,name")
	var got struct {
		BuildType []map[string]any `json:"buildType"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.NotEmpty(t, got.BuildType)
	require.NotContains(t, got.BuildType[0], "projectId", "unrequested field leaked: %s", out)
}

// With pipelines present, --limit N must still return N classic jobs when more than N exist.
func TestJobListLimitSkipsPipelineJobsAcrossPages(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)
	ts.Handle("GET /app/rest/buildTypes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// First 4 belong to the pipeline project TestProject_CI; 2 classic jobs follow. Server honors count:4 via nextHref.
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte(`{"count":2,"buildType":[{"id":"A","name":"A","projectId":"Other"},{"id":"B","name":"B","projectId":"Other"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":4,"nextHref":"/app/rest/buildTypes?page=2","buildType":[` +
			`{"id":"P1","name":"P1","projectId":"TestProject_CI"},{"id":"P2","name":"P2","projectId":"TestProject_CI"},` +
			`{"id":"P3","name":"P3","projectId":"TestProject_CI"},{"id":"P4","name":"P4","projectId":"TestProject_CI"}]}`))
	})
	out := cmdtest.CaptureOutput(t, ts.Factory, "job", "list", "--limit", "2", "--json=id")
	var got struct {
		BuildType []map[string]any `json:"buildType"`
	}
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&got)) // stderr truncation hint follows the JSON
	require.Len(t, got.BuildType, 2, "expected 2 classic jobs (A, B): %s", out)
}
