package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"time"

	"github.com/immich-app/immich-auto-album/internal/immich"
)

const batchSize = 500

type Config struct {
	AlbumID          string
	BaseDate         time.Time
	Years            int
	Threshold        int
	Limit            int
	PageSize         int
	IncludeToday     bool
	IncludeYesterday bool
	IncludeTomorrow  bool
}

func Run(ctx context.Context, client *immich.Client, cfg Config) error {
	album, err := client.GetAlbumInfo(ctx, cfg.AlbumID, false)
	if err != nil {
		return err
	}

	if len(album.Assets) > 0 {
		slog.Info("Removing assets from album", "album", album.AlbumName, "count", len(album.Assets))
		if err := removeAlbumAssets(ctx, client, cfg.AlbumID, album.Assets); err != nil {
			return err
		}
	}

	candidates, delta, err := gatherCandidates(ctx, client, cfg)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return errors.New("no candidate assets found")
	}

	chosen := pickRandom(candidates, cfg.Limit)
	slog.Info("Picked assets", "count", len(chosen), "candidates", len(candidates), "expanded_days", delta)

	if err := addAlbumAssets(ctx, client, cfg.AlbumID, chosen); err != nil {
		return err
	}

	slog.Info("Album updated", "album", album.AlbumName, "count", len(chosen))
	return nil
}

func removeAlbumAssets(ctx context.Context, client *immich.Client, albumID string, assets []immich.Asset) error {
	ids := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.ID == "" {
			continue
		}
		ids = append(ids, asset.ID)
	}

	for _, chunk := range chunkIDs(ids, batchSize) {
		if _, err := client.RemoveAssetsFromAlbum(ctx, albumID, chunk); err != nil {
			return err
		}
	}
	return nil
}

func addAlbumAssets(ctx context.Context, client *immich.Client, albumID string, ids []string) error {
	for _, chunk := range chunkIDs(ids, batchSize) {
		if _, err := client.AddAssetsToAlbum(ctx, albumID, chunk); err != nil {
			return err
		}
	}
	return nil
}

func gatherCandidates(ctx context.Context, client *immich.Client, cfg Config) ([]string, int, error) {
	if cfg.Years <= 0 {
		return nil, 0, errors.New("years must be greater than 0")
	}

	baseMonth := cfg.BaseDate.Month()
	baseDay := cfg.BaseDate.Day()
	loc := cfg.BaseDate.Location()
	baseYear := cfg.BaseDate.Year()

	found := map[string]struct{}{}
	if cfg.IncludeToday {
		if err := addAnyYearDay(ctx, client, found, cfg.BaseDate, 0, cfg.PageSize); err != nil {
			return nil, 0, err
		}
	}
	if cfg.IncludeYesterday {
		if err := addAnyYearDay(ctx, client, found, cfg.BaseDate, -1, cfg.PageSize); err != nil {
			return nil, 0, err
		}
	}
	if cfg.IncludeTomorrow {
		if err := addAnyYearDay(ctx, client, found, cfg.BaseDate, 1, cfg.PageSize); err != nil {
			return nil, 0, err
		}
	}

	delta := 0
	for len(found) < cfg.Threshold {
		offsets := []int{0}
		if delta > 0 {
			offsets = []int{-delta, delta}
		}

		addedThisRound := 0
		for yearOffset := 0; yearOffset < cfg.Years; yearOffset++ {
			year := baseYear - yearOffset
			for _, dayOffset := range offsets {
				date := time.Date(year, baseMonth, baseDay, 0, 0, 0, 0, loc).AddDate(0, 0, dayOffset)
				start := date
				end := date.AddDate(0, 0, 1)

				assets, err := searchByDate(ctx, client, start, end, cfg.PageSize)
				if err != nil {
					return nil, delta, err
				}

				addedThisRound += addAssets(found, assets)
			}
		}

		if len(found) >= cfg.Threshold {
			break
		}

		if delta >= 366 && addedThisRound == 0 {
			return nil, delta, fmt.Errorf("only found %d assets after expanding +/- %d days", len(found), delta)
		}

		delta++
	}

	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	return ids, delta, nil
}

func addAnyYearDay(ctx context.Context, client *immich.Client, found map[string]struct{}, baseDate time.Time, dayOffset int, pageSize int) error {
	const earliestYear = 1970
	currentYear := time.Now().Year()
	loc := baseDate.Location()

	for year := currentYear; year >= earliestYear; year-- {
		date := time.Date(year, baseDate.Month(), baseDate.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, dayOffset)
		start := date
		end := date.AddDate(0, 0, 1)

		assets, err := searchByDate(ctx, client, start, end, pageSize)
		if err != nil {
			return err
		}
		addAssets(found, assets)
	}
	return nil
}

func addAssets(found map[string]struct{}, assets []immich.Asset) int {
	added := 0
	for _, asset := range assets {
		if asset.ID == "" {
			continue
		}
		if _, exists := found[asset.ID]; exists {
			continue
		}
		found[asset.ID] = struct{}{}
		added++
	}
	return added
}

func searchByDate(ctx context.Context, client *immich.Client, start, end time.Time, pageSize int) ([]immich.Asset, error) {
	if pageSize <= 0 {
		pageSize = 1000
	}

	page := 1
	assets := []immich.Asset{}
	for {
		req := immich.MetadataSearchRequest{
			TakenAfter:  start.Format(time.RFC3339),
			TakenBefore: end.Format(time.RFC3339),
			Type:        "IMAGE",
			Page:        page,
			Size:        pageSize,
		}
		resp, err := client.SearchAssetsMetadata(ctx, req)
		if err != nil {
			return nil, err
		}
		assets = append(assets, resp.Assets.Items...)

		if resp.Assets.NextPage == nil || *resp.Assets.NextPage == "" {
			break
		}

		next, err := parseNextPage(*resp.Assets.NextPage)
		if err != nil || next <= page {
			break
		}
		page = next
	}

	slog.Debug("search", "start", start, "end", end, "count", len(assets))

	return assets, nil
}

func parseNextPage(next string) (int, error) {
	var page int
	_, err := fmt.Sscanf(next, "%d", &page)
	if err != nil {
		return 0, err
	}
	return page, nil
}

func pickRandom(ids []string, limit int) []string {
	if limit <= 0 || len(ids) == 0 {
		return nil
	}
	if limit >= len(ids) {
		return ids
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	rng.Shuffle(len(ids), func(i, j int) {
		ids[i], ids[j] = ids[j], ids[i]
	})

	return ids[:limit]
}

func chunkIDs(ids []string, size int) [][]string {
	if size <= 0 {
		return [][]string{ids}
	}

	chunks := [][]string{}
	for i := 0; i < len(ids); i += size {
		end := i + size
		if end > len(ids) {
			end = len(ids)
		}
		chunks = append(chunks, ids[i:end])
	}
	return chunks
}
