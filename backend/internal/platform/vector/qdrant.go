package vector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Client is a small typed wrapper around the Qdrant REST API. The app only
// needs collection management, upsert/delete and top-K similarity search.
type Client struct {
	baseURL    string
	apiKey     string
	collection string
	http       *http.Client
}

type Point struct {
	ID      string         `json:"id"`
	Vector  []float32      `json:"vector"`
	Payload map[string]any `json:"payload"`
}

type SearchHit struct {
	FAQID    string
	Question string
	Category string
	Score    float64
}

func New(baseURL, apiKey, collection string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		collection: collection,
		http:       &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("api-key", c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("qdrant %s %s: status %d: %s", method, path, resp.StatusCode, truncate(string(raw), 300))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode qdrant response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (c *Client) Collection() string { return c.collection }

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodGet, "/readyz", nil, nil)
	return err
}

// EnsureCollection creates the collection when missing and recreates it when
// the configured vector dimension changed. The boolean reports whether the
// caller must (re)index all FAQ documents.
func (c *Client) EnsureCollection(ctx context.Context, dim int) (bool, error) {
	var info struct {
		Result struct {
			Config struct {
				Params struct {
					Vectors struct {
						Size int `json:"size"`
					} `json:"vectors"`
				} `json:"params"`
			} `json:"config"`
		} `json:"result"`
	}
	status, err := c.do(ctx, http.MethodGet, "/collections/"+c.collection, nil, &info)
	if err == nil {
		if info.Result.Config.Params.Vectors.Size == dim {
			return false, nil
		}
		if _, err := c.do(ctx, http.MethodDelete, "/collections/"+c.collection, nil, nil); err != nil {
			return false, fmt.Errorf("drop collection with mismatched dim: %w", err)
		}
	} else if status != http.StatusNotFound {
		return false, err
	}
	body := map[string]any{
		"vectors": map[string]any{"size": dim, "distance": "Cosine"},
	}
	if _, err := c.do(ctx, http.MethodPut, "/collections/"+c.collection, body, nil); err != nil {
		return false, fmt.Errorf("create collection: %w", err)
	}
	return true, nil
}

func (c *Client) Count(ctx context.Context) (int, error) {
	var out struct {
		Result struct {
			Count int `json:"count"`
		} `json:"result"`
	}
	if _, err := c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/count", map[string]any{"exact": true}, &out); err != nil {
		return 0, err
	}
	return out.Result.Count, nil
}

func (c *Client) Upsert(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	body := map[string]any{"points": points}
	_, err := c.do(ctx, http.MethodPut, "/collections/"+c.collection+"/points?wait=true", body, nil)
	return err
}

func (c *Client) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	body := map[string]any{"points": ids}
	_, err := c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/delete?wait=true", body, nil)
	return err
}

// PointMeta is the lightweight index entry used for reconciliation: the point
// id plus the FAQ version recorded in its payload.
type PointMeta struct {
	ID      string
	Version int64
}

// ListPoints pages through every point in the collection (id + payload only)
// so reconciliation can compare the vector index against PostgreSQL.
func (c *Client) ListPoints(ctx context.Context, workspaceID string) ([]PointMeta, error) {
	const pageSize = 256
	out := make([]PointMeta, 0, 64)
	var offset any
	for {
		body := map[string]any{
			"limit":        pageSize,
			"with_payload": true,
			"with_vector":  false,
		}
		if workspaceID != "" {
			body["filter"] = map[string]any{
				"must": []map[string]any{
					{"key": "workspace_id", "match": map[string]any{"value": workspaceID}},
				},
			}
		}
		if offset != nil {
			body["offset"] = offset
		}
		var resp struct {
			Result struct {
				Points []struct {
					ID      any            `json:"id"`
					Payload map[string]any `json:"payload"`
				} `json:"points"`
				NextPageOffset any `json:"next_page_offset"`
			} `json:"result"`
		}
		if _, err := c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/scroll", body, &resp); err != nil {
			return nil, err
		}
		for _, p := range resp.Result.Points {
			pm := PointMeta{}
			switch v := p.ID.(type) {
			case string:
				pm.ID = v
			case float64:
				pm.ID = strconv.FormatInt(int64(v), 10)
			}
			if v, ok := p.Payload["version"].(float64); ok {
				pm.Version = int64(v)
			}
			out = append(out, pm)
		}
		if resp.Result.NextPageOffset == nil || len(resp.Result.Points) == 0 {
			break
		}
		offset = resp.Result.NextPageOffset
	}
	return out, nil
}

func (c *Client) Search(ctx context.Context, vec []float32, limit int, workspaceID string) ([]SearchHit, error) {
	must := []map[string]any{
		{"key": "is_active", "match": map[string]any{"value": true}},
	}
	if workspaceID != "" {
		must = append(must, map[string]any{"key": "workspace_id", "match": map[string]any{"value": workspaceID}})
	}
	body := map[string]any{
		"vector":       vec,
		"limit":        limit,
		"with_payload": true,
		"filter": map[string]any{
			"must": must,
		},
	}
	var out struct {
		Result []struct {
			Score   float64        `json:"score"`
			Payload map[string]any `json:"payload"`
		} `json:"result"`
	}
	if _, err := c.do(ctx, http.MethodPost, "/collections/"+c.collection+"/points/search", body, &out); err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(out.Result))
	for _, r := range out.Result {
		h := SearchHit{Score: r.Score}
		if v, ok := r.Payload["faq_id"].(string); ok {
			h.FAQID = v
		}
		if v, ok := r.Payload["question"].(string); ok {
			h.Question = v
		}
		if v, ok := r.Payload["category"].(string); ok {
			h.Category = v
		}
		hits = append(hits, h)
	}
	return hits, nil
}
