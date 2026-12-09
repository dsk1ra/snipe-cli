package embed

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestCachedOnlyEmbedsMisses(t *testing.T) {
	var n int
	count := func(_ context.Context, texts []string) ([][]float64, error) {
		n += len(texts)
		out := make([][]float64, len(texts))
		for i, s := range texts {
			out[i] = []float64{float64(len(s))}
		}
		return out, nil
	}
	p := filepath.Join(t.TempDir(), "cache", "embed.json")
	e := Cached(p, "fp1", count)
	a, _ := e(context.Background(), []string{"one two", "three"})
	b, _ := e(context.Background(), []string{"three", "one two", "four"})
	if n != 3 || !slices.Equal(a[0], b[1]) {
		t.Errorf("embedded %d texts", n)
	}
	Cached(p, "fp2", count)(context.Background(), []string{"three"})
	if n != 4 {
		t.Errorf("a new fingerprint must discard the cache, embedded %d", n)
	}
}
