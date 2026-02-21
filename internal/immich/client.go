package immich

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) GetAllAlbums(ctx context.Context) ([]Album, error) {
	var albums []Album
	if err := c.doJSON(ctx, http.MethodGet, "/albums", nil, nil, &albums); err != nil {
		return nil, err
	}
	return albums, nil
}

func (c *Client) GetAlbumInfo(ctx context.Context, albumID string, withoutAssets bool) (Album, error) {
	query := url.Values{}
	if withoutAssets {
		query.Set("withoutAssets", "true")
	}
	var album Album
	if err := c.doJSON(ctx, http.MethodGet, "/albums/"+albumID, query, nil, &album); err != nil {
		return Album{}, err
	}
	return album, nil
}

func (c *Client) RemoveAssetsFromAlbum(ctx context.Context, albumID string, assetIDs []string) ([]BulkIDResponse, error) {
	payload := BulkIDs{IDs: assetIDs}
	var resp []BulkIDResponse
	if err := c.doJSON(ctx, http.MethodDelete, "/albums/"+albumID+"/assets", nil, payload, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func (c *Client) AddAssetsToAlbum(ctx context.Context, albumID string, assetIDs []string) ([]BulkIDResponse, error) {
	payload := BulkIDs{IDs: assetIDs}
	var resp []BulkIDResponse
	if err := c.doJSON(ctx, http.MethodPut, "/albums/"+albumID+"/assets", nil, payload, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func (c *Client) SearchAssetsMetadata(ctx context.Context, req MetadataSearchRequest) (SearchResponse, error) {
	var resp SearchResponse
	if err := c.doJSON(ctx, http.MethodPost, "/search/metadata", nil, req, &resp); err != nil {
		return SearchResponse{}, err
	}
	return resp, nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, query url.Values, body any, out any) error {
	endpointURL, err := c.buildURL(endpoint, query)
	if err != nil {
		return err
	}

	var reader io.Reader
	if body != nil {
		buf := &bytes.Buffer{}
		if err := json.NewEncoder(buf).Encode(body); err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = buf
	}

	req, err := http.NewRequestWithContext(ctx, method, endpointURL, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("x-api-key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("immich api %s %s: %s: %s", method, endpoint, resp.Status, strings.TrimSpace(string(message)))
	}

	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *Client) buildURL(endpoint string, query url.Values) (string, error) {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("invalid base url: %w", err)
	}
	cleanEndpoint := strings.TrimPrefix(endpoint, "/")
	base.Path = path.Join(strings.TrimRight(base.Path, "/"), cleanEndpoint)
	if len(query) > 0 {
		base.RawQuery = query.Encode()
	}
	return base.String(), nil
}
