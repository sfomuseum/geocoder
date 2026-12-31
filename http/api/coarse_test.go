package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aaronland/go-pagination"
	"github.com/aaronland/go-pagination/countable"
	"github.com/paulmach/orb/geojson"
	"github.com/sfomuseum/geocoder/coarse"
	"github.com/sfomuseum/geocoder/x/vec"
)

type stubGeocoder struct {
	coarse.NullGeocoder
	called   bool
	last_req *coarse.QueryRequest
}

func (g *stubGeocoder) Query(ctx context.Context, req *coarse.QueryRequest, pg_opts pagination.Options) ([]*geojson.Feature, pagination.Results, error) {

	g.called = true
	g.last_req = req

	features := make([]*geojson.Feature, 0)
	pg_rsp, err := countable.NewResultsFromCountWithOptions(pg_opts, 0)

	if err != nil {
		return nil, nil, err
	}

	return features, pg_rsp, nil
}

func newTestRequest(values url.Values) *http.Request {

	encoded := values.Encode()
	body := strings.NewReader(encoded)
	req := httptest.NewRequest(http.MethodPost, "/api/query/", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return req
}

func TestCoarseGeocoderHandlerValidation(t *testing.T) {

	stub := new(stubGeocoder)

	opts := &CoarseGeocoderHandlerOptions{
		Geocoder:             stub,
		PaginationPerPage:    10,
		QueryTimeout:         5,
		AllowQueryEmbeddings: false,
	}

	handler, err := CoarseGeocoderHandler(opts)

	if err != nil {
		t.Fatalf("Failed to create handler, %v", err)
	}

	get_req := httptest.NewRequest(http.MethodGet, "/api/query/", nil)
	get_rsp := httptest.NewRecorder()
	handler.ServeHTTP(get_rsp, get_req)

	if get_rsp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("Expected status %d for GET, got %d", http.StatusMethodNotAllowed, get_rsp.Code)
	}

	cases := []struct {
		name   string
		values url.Values
		status int
	}{
		{
			name:   "missing query",
			values: url.Values{},
			status: http.StatusBadRequest,
		},
		{
			name: "invalid bounds",
			values: url.Values{
				"query":  []string{"San Francisco"},
				"bounds": []string{"not-a-bbox"},
			},
			status: http.StatusBadRequest,
		},
		{
			name: "invalid date-starts",
			values: url.Values{
				"query":       []string{"San Francisco"},
				"date-starts": []string{"not-a-date"},
			},
			status: http.StatusBadRequest,
		},
		{
			name: "invalid date-ends",
			values: url.Values{
				"query":     []string{"San Francisco"},
				"date-ends": []string{"not-a-date"},
			},
			status: http.StatusBadRequest,
		},
		{
			name: "embeddings disabled",
			values: url.Values{
				"query-embeddings": []string{"[0.1, 0.2]"},
			},
			status: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {

			stub.called = false
			stub.last_req = nil

			req := newTestRequest(tc.values)
			rsp := httptest.NewRecorder()
			handler.ServeHTTP(rsp, req)

			if rsp.Code != tc.status {
				t.Fatalf("Expected status %d, got %d", tc.status, rsp.Code)
			}

			if stub.called {
				t.Fatalf("Expected geocoder.Query not to be called")
			}
		})
	}
}

func TestCoarseGeocoderHandlerEmbeddingDimensions(t *testing.T) {

	stub := new(stubGeocoder)

	opts := &CoarseGeocoderHandlerOptions{
		Geocoder:             stub,
		PaginationPerPage:    10,
		QueryTimeout:         5,
		AllowQueryEmbeddings: true,
	}

	handler, err := CoarseGeocoderHandler(opts)

	if err != nil {
		t.Fatalf("Failed to create handler, %v", err)
	}

	values := url.Values{
		"query-embeddings": []string{"[0.1, 0.2, 0.3]"},
	}

	req := newTestRequest(values)
	rsp := httptest.NewRecorder()
	handler.ServeHTTP(rsp, req)

	if rsp.Code != http.StatusBadRequest {
		t.Fatalf("Expected status %d, got %d", http.StatusBadRequest, rsp.Code)
	}

	if stub.called {
		t.Fatalf("Expected geocoder.Query not to be called")
	}

	emb := make([]float32, vec.DEFAULT_EMBEDDINGS_DIMENSIONS)
	emb[0] = 0.25
	enc_emb, err := json.Marshal(emb)

	if err != nil {
		t.Fatalf("Failed to marshal embeddings, %v", err)
	}

	ok_values := url.Values{
		"query-embeddings": []string{string(enc_emb)},
	}

	ok_req := newTestRequest(ok_values)
	ok_rsp := httptest.NewRecorder()
	handler.ServeHTTP(ok_rsp, ok_req)

	if ok_rsp.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, ok_rsp.Code)
	}

	if !stub.called {
		t.Fatalf("Expected geocoder.Query to be called")
	}

	if len(stub.last_req.QueryEmbeddings) != vec.DEFAULT_EMBEDDINGS_DIMENSIONS {
		t.Fatalf("Expected %d embedding dimensions, got %d", vec.DEFAULT_EMBEDDINGS_DIMENSIONS, len(stub.last_req.QueryEmbeddings))
	}
}

func TestCoarseGeocoderHandlerMultiValueParams(t *testing.T) {

	stub := new(stubGeocoder)

	opts := &CoarseGeocoderHandlerOptions{
		Geocoder:             stub,
		PaginationPerPage:    10,
		QueryTimeout:         5,
		AllowQueryEmbeddings: false,
	}

	handler, err := CoarseGeocoderHandler(opts)

	if err != nil {
		t.Fatalf("Failed to create handler, %v", err)
	}

	values := url.Values{
		"query":      []string{"SF"},
		"country":    []string{"US", "CA"},
		"placetype":  []string{"locality", "region"},
		"belongs-to": []string{"wof:id=1", "wof:id=2"},
		"lang":       []string{"eng"},
		"tag":        []string{"preferred"},
	}

	req := newTestRequest(values)
	rsp := httptest.NewRecorder()
	handler.ServeHTTP(rsp, req)

	if rsp.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d", http.StatusOK, rsp.Code)
	}

	if !stub.called {
		t.Fatalf("Expected geocoder.Query to be called")
	}

	if len(stub.last_req.Country) != 2 {
		t.Fatalf("Expected 2 countries, got %d", len(stub.last_req.Country))
	}

	if len(stub.last_req.Placetype) != 2 {
		t.Fatalf("Expected 2 placetypes, got %d", len(stub.last_req.Placetype))
	}

	if len(stub.last_req.BelongsTo) != 2 {
		t.Fatalf("Expected 2 belongs-to IDs, got %d", len(stub.last_req.BelongsTo))
	}

	if stub.last_req.Lang != "eng" {
		t.Fatalf("Expected lang 'eng', got '%s'", stub.last_req.Lang)
	}

	if stub.last_req.Tag != "preferred" {
		t.Fatalf("Expected tag 'preferred', got '%s'", stub.last_req.Tag)
	}

	if rsp.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("Expected X-Content-Type-Options 'nosniff', got '%s'", rsp.Header().Get("X-Content-Type-Options"))
	}
}

func TestCoarseGeocoderHandlerBodyLimitAndNegativePage(t *testing.T) {

	stub := new(stubGeocoder)

	opts := &CoarseGeocoderHandlerOptions{
		Geocoder:             stub,
		PaginationPerPage:    10,
		QueryTimeout:         5,
		AllowQueryEmbeddings: false,
	}

	handler, err := CoarseGeocoderHandler(opts)

	if err != nil {
		t.Fatalf("Failed to create handler, %v", err)
	}

	oversized := strings.Repeat("a", int(max_text_body_bytes)+100)
	big_req := newTestRequest(url.Values{"query": []string{oversized}})
	big_rsp := httptest.NewRecorder()
	handler.ServeHTTP(big_rsp, big_req)

	if big_rsp.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("Expected status %d for oversized body, got %d", http.StatusRequestEntityTooLarge, big_rsp.Code)
	}

	if stub.called {
		t.Fatalf("Expected geocoder.Query not to be called for oversized body")
	}

	neg_req := newTestRequest(url.Values{
		"query": []string{"SF"},
		"page":  []string{"-1"},
	})
	neg_rsp := httptest.NewRecorder()
	handler.ServeHTTP(neg_rsp, neg_req)

	if neg_rsp.Code != http.StatusBadRequest {
		t.Fatalf("Expected status %d for negative page, got %d", http.StatusBadRequest, neg_rsp.Code)
	}

	if stub.called {
		t.Fatalf("Expected geocoder.Query not to be called for negative page")
	}
}
