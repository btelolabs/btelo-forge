package ai

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// TestALocalModelIsAskedAgainOnAConnectionItsServerClosed is what llama-server does: it streams an answer and closes
// the connection without saying so, and the next question, sent on that connection, must still be answered.
func TestALocalModelIsAskedAgainOnAConnectionItsServerClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		event := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n"
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nTransfer-Encoding: chunked\r\n\r\n")
		writeChunk(buf, event)
		buf.WriteString("0\r\n\r\n")
		buf.Flush()
	}))
	defer srv.Close()
	ep := Endpoint{URL: srv.URL, Model: "m", Client: &http.Client{}, Local: true}
	for i := range 40 {
		answer, err := ep.Complete(context.Background(), []Message{{Role: User, Text: "hello"}}, Options{})
		if err != nil || answer != "hi" {
			t.Fatalf("question %d: %q, %v", i+1, answer, err)
		}
	}
}

func writeChunk(w *bufio.ReadWriter, s string) {
	w.WriteString(strconv.FormatInt(int64(len(s)), 16) + "\r\n" + s + "\r\n")
}
