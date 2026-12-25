package stream

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// a client that doesn't read ends its stream, instead of holding it forever
func TestSendTimeout(t *testing.T) {
	defer func(d time.Duration) { writeTimeout = d }(writeTimeout)
	writeTimeout = 200 * time.Millisecond

	ended := make(chan struct{})
	server := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		message := strings.Repeat("x", 1<<20) // the buffers of the connection hold a few
		for {
			if err := send(ws, message); err != nil {
				close(ended)
				return
			}
		}
	}))
	defer server.Close()
	ws, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http"), "", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the stream still waits for the client")
	}
}
