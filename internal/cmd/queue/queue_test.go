package queue_test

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

func TestQueueList(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)
	f := ts.Factory

	cmdtest.RunCmdWithFactory(T, f, "queue", "list", "--limit", "10")
	cmdtest.RunCmdWithFactory(T, f, "queue", "list", "--job", "TestProject_Build")
	cmdtest.RunCmdWithFactory(T, f, "queue", "list", "--json")
}

func TestQueueList_empty(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)
	got := cmdtest.CaptureOutput(t, ts.Factory, "queue", "list")
	assert.Equal(t, "No runs in queue\n\nTip: Nothing is queued; 'teamcity run list' shows recent runs\n", got)
}

func TestQueueList_waitReason(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)
	ts.Handle("GET /app/rest/buildQueue", func(w http.ResponseWriter, r *http.Request) {
		cmdtest.JSON(w, api.BuildQueue{
			Count: 2,
			Builds: []api.QueuedBuild{
				{
					ID:          200,
					BuildTypeID: "MyProject_Build",
					State:       "queued",
					BranchName:  "main",
					WaitReason:  "Waiting for build #199 in chain",
				},
				{
					ID:          201,
					BuildTypeID: "MyProject_Test",
					State:       "queued",
					BranchName:  "main",
				},
			},
		})
	})

	got := cmdtest.CaptureOutput(t, ts.Factory, "queue", "list")
	assert.Contains(t, got, "Waiting for build #199 in chain")
	assert.Contains(t, got, "WAIT REASON")
}

func TestQueueListWeb(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)

	out := cmdtest.CaptureOutput(t, ts.Factory, "queue", "list", "--web")
	want := ts.URL + "/queue.html"
	if !strings.Contains(out, want) {
		t.Fatalf("--web output = %q, want it to contain %q", out, want)
	}
}

func TestQueueListWebValidatesLimit(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)

	cmdtest.RunCmdWithFactoryExpectErr(t, ts.Factory, "limit", "queue", "list", "--limit", "-1", "--web")
}

func TestQueueRemove(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)

	cmdtest.RunCmdWithFactory(T, ts.Factory, "queue", "remove", "100")
}

func TestQueueTop(T *testing.T) {
	ts := cmdtest.SetupMockClient(T)

	cmdtest.RunCmdWithFactory(T, ts.Factory, "queue", "top", "100")
}

// --json=state must not emit an id the user did not request (and the server did not send).
func TestQueueListJSONFieldsNoPhantomID(t *testing.T) {
	ts := cmdtest.SetupMockClient(t)
	ts.Handle("GET /app/rest/buildQueue", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"build":[{"state":"queued"}]}`))
	})
	out := cmdtest.CaptureOutput(t, ts.Factory, "queue", "list", "--json=state")
	var got struct {
		Build []map[string]any `json:"build"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.NotEmpty(t, got.Build)
	require.NotContains(t, got.Build[0], "id", "phantom id emitted: %s", out)
}
