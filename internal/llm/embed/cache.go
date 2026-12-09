package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/dsk1ra/snipe-cli/internal/store/state"
)

// Func embeds texts in order. Injected so tests need no Ollama.
type Func func(ctx context.Context, texts []string) ([][]float64, error)

type cacheFile struct {
	Model string               `json:"model"`
	Vecs  map[string][]float64 `json:"vecs"`
}

// Cached wraps fn with a text → vector file. Derived data: deleting it costs
// one re-embed. A different fingerprint discards the lot, because cosine across
// two embedders is meaningless without looking wrong.
func Cached(path, fingerprint string, fn Func) Func {
	return func(ctx context.Context, texts []string) ([][]float64, error) {
		c := cacheFile{Model: fingerprint, Vecs: map[string][]float64{}}
		if b, err := os.ReadFile(path); err == nil {
			var got cacheFile
			if json.Unmarshal(b, &got) == nil && got.Model == fingerprint && got.Vecs != nil {
				c = got
			}
		}
		var miss []string
		seen := map[string]bool{}
		for _, t := range texts {
			if _, ok := c.Vecs[t]; !ok && !seen[t] {
				seen[t] = true
				miss = append(miss, t)
			}
		}
		if len(miss) > 0 {
			vecs, err := fn(ctx, miss)
			if err != nil {
				return nil, err
			}
			if len(vecs) != len(miss) {
				return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(miss))
			}
			for i, t := range miss {
				c.Vecs[t] = vecs[i]
			}
			b, err := json.Marshal(c)
			if err != nil {
				return nil, err
			}
			if err := state.WriteAtomic(path, b); err != nil {
				return nil, err
			}
		}
		out := make([][]float64, len(texts))
		for i, t := range texts {
			out[i] = c.Vecs[t]
		}
		return out, nil
	}
}
