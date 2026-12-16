package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const execMarker = "__TC_EXEC_7f3a9e2b__"

func TestNormalizeLineEndings(T *testing.T) {
	T.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"unix newlines unchanged", "a\nb\nc", "a\nb\nc"},
		{"windows CRLF to LF", "a\r\nb\r\nc", "a\nb\nc"},
		{"bare CR removed", "a\rb\rc", "abc"},
		{"mixed endings", "a\r\nb\rc\nd", "a\nbc\nd"},
		{"empty string", "", ""},
	}

	for _, tc := range tests {
		T.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, normalizeLineEndings(tc.input))
		})
	}
}

func TestExtractExecOutput(T *testing.T) {
	T.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "extracts between markers",
			input: "preamble\n" + execMarker + "\nhello world\n" + execMarker + "\npostamble",
			want:  "hello world",
		},
		{
			name:  "no start marker",
			input: "just some text",
			want:  "",
		},
		{
			name:  "only start marker",
			input: execMarker + "\npartial output",
			want:  "partial output",
		},
		{
			name:  "empty between markers",
			input: execMarker + "\n" + execMarker,
			want:  "",
		},
		{
			name:  "handles CRLF",
			input: "pre\r\n" + execMarker + "\r\nresult\r\n" + execMarker + "\r\npost",
			want:  "result",
		},
		{
			name: "powershell absolute cursor positioning between output and closing marker",
			input: "\x1b[m" + execMarker + "\x1b[?25l\r\nhello_5840" +
				"\x1b[11;1H" + execMarker + "\r\n\x1b[?25h",
			want: "hello_5840",
		},
	}

	for _, tc := range tests {
		T.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, extractExecOutput(tc.input, execMarker))
		})
	}
}

func TestStripANSI(T *testing.T) {
	T.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain text unchanged", "hello world", "hello world"},
		{"CSI color sequence", "\x1b[93mwarn\x1b[m", "warn"},
		{"CSI cursor hide/show", "\x1b[?25lA\x1b[?25h", "A"},
		{"CSI absolute cursor positioning", "A\x1b[11;1HB", "AB"},
		{"OSC window title with BEL terminator", "\x1b]0;title\aX", "X"},
		{"OSC with ESC \\ terminator", "\x1b]0;title\x1b\\X", "X"},
		{"preserves CR and LF", "line1\r\nline2\n", "line1\r\nline2\n"},
	}

	for _, tc := range tests {
		T.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, stripANSI(tc.input))
		})
	}
}

func TestExecExitCode(t *testing.T) {
	for _, tt := range []struct {
		status   string
		code     int
		complete bool
	}{
		{"0\n", 0, true}, {"42\n", 42, true}, {"True\n", 0, true}, {"False\n", 1, true}, {"2", 0, false}, {"$?\n", 0, false},
	} {
		code, complete := execExitCode(execMarker+"\noutput"+execMarker+":"+tt.status, execMarker)
		assert.Equal(t, tt.complete, complete, tt.status)
		assert.Equal(t, tt.code, code, tt.status)
	}
}

func TestExecDoesNotDispatchAfterDeadline(t *testing.T) {
	messages := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("$ "))
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				close(messages)
				return
			}
			messages <- string(msg)
		}
	}))
	defer server.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	require.NoError(t, err)
	conn := &Conn{conn: ws, done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, conn.Exec(ctx, "must-not-run"), context.DeadlineExceeded)
	for message := range messages {
		t.Errorf("dispatched after deadline: %q", message)
	}
}
