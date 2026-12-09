package phase1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dsk1ra/snipe-cli/internal/llm/ollama"
)

// A model that will not fit on the GPU is retried once with fewer layers; one
// that fits is sent exactly as before, with no num_gpu in the body.
func TestChatOOMFallback(t *testing.T) {
	var sent []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Options map[string]any `json:"options"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		n, _ := body.Options["num_gpu"].(float64)
		sent = append(sent, int(n))
		if n == 0 {
			http.Error(w, `{"error":"llama-server process has terminated: cudaMalloc failed: out of memory"}`, 500)
			return
		}
		_, _ = w.Write([]byte(`{"message":{"content":"{\"ok\":true}"}}`))
	}))
	defer srv.Close()

	var out struct{ OK bool }
	req := ollama.Request{Model: "m", User: "u", Label: "p1.score"}
	if err := chatOOMFallback(context.Background(), ollama.New(srv.URL, nil), req, &out); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[0] != 0 || sent[1] != fallbackGPULayers || !out.OK {
		t.Fatalf("num_gpu sent %v, out %+v; want [0 %d] and ok", sent, out, fallbackGPULayers)
	}

	// Any other failure is returned as is, not retried.
	sent = nil
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, 0)
		http.Error(w, `{"error":"model not found"}`, 404)
	})
	if err := chatOOMFallback(context.Background(), ollama.New(srv.URL, nil), req, &out); err == nil || len(sent) != 1 {
		t.Fatalf("err %v after %d calls; want an error after 1", err, len(sent))
	}
}
