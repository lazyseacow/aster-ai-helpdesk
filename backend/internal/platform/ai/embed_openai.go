package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// OpenAIEmbedder calls an OpenAI-compatible /embeddings endpoint. The vector
// dimension must match EMBEDDING_DIM and the Qdrant collection dimension.
type OpenAIEmbedder struct {
	baseURL string
	apiKey  string
	model   string
	dim     int
	http    *http.Client
}

func NewOpenAIEmbedder(baseURL, apiKey, model string, dim int) *OpenAIEmbedder {
	return &OpenAIEmbedder{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		dim:     dim,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (e *OpenAIEmbedder) Name() string { return "openai:" + e.model }
func (e *OpenAIEmbedder) Dim() int     { return e.dim }

type embeddingResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	vecs, status, raw, err := e.call(ctx, texts, true)
	if err != nil && status == http.StatusBadRequest && (strings.Contains(strings.ToLower(raw), "dimension") || strings.Contains(strings.ToLower(raw), "unsupported")) {
		vecs, _, _, err = e.call(ctx, texts, false)
	}
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(texts) {
		return nil, fmt.Errorf("embedding count mismatch: got %d, want %d", len(vecs), len(texts))
	}
	for i := range vecs {
		if len(vecs[i]) != e.dim {
			return nil, fmt.Errorf("embedding dimension mismatch: model %s returned %d, but EMBEDDING_DIM=%d; set EMBEDDING_DIM to %d and restart",
				e.model, len(vecs[i]), e.dim, len(vecs[i]))
		}
		normalize(vecs[i])
	}
	return vecs, nil
}

func (e *OpenAIEmbedder) call(ctx context.Context, texts []string, withDimensions bool) ([][]float32, int, string, error) {
	body := map[string]any{
		"model": e.model,
		"input": texts,
	}
	if withDimensions {
		body["dimensions"] = e.dim
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.apiKey)
	resp, err := e.http.Do(req)
	if err != nil {
		return nil, 0, "", fmt.Errorf("embedding request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, resp.StatusCode, "", fmt.Errorf("read embedding response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, string(raw), fmt.Errorf("embedding upstream status %d: %s", resp.StatusCode, truncateRunes(string(raw), 240))
	}
	var parsed embeddingResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, resp.StatusCode, string(raw), fmt.Errorf("decode embedding response: %w", err)
	}
	if parsed.Error != nil {
		return nil, resp.StatusCode, string(raw), fmt.Errorf("embedding error: %s", truncateRunes(parsed.Error.Message, 200))
	}
	sort.Slice(parsed.Data, func(i, j int) bool { return parsed.Data[i].Index < parsed.Data[j].Index })
	out := make([][]float32, len(parsed.Data))
	for i, d := range parsed.Data {
		out[i] = d.Embedding
	}
	return out, resp.StatusCode, string(raw), nil
}

func normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return
	}
	inv := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= inv
	}
}

// Cosine returns cosine similarity for two L2-normalized vectors.
func Cosine(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var dot float64
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
	}
	return dot
}
