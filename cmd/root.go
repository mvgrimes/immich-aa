package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/immich-app/immich-auto-album/internal/app"
	"github.com/immich-app/immich-auto-album/internal/immich"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const Version = "0.1.0"

type Config struct {
	ServerURL string `mapstructure:"server_url"`
	APIKey    string `mapstructure:"api_key"`
	AlbumID   string `mapstructure:"album_id"`
	AlbumName string `mapstructure:"album_name"`
	Date      string `mapstructure:"date"`
	Years     int    `mapstructure:"years"`
	Threshold int    `mapstructure:"threshold"`
	Limit     int    `mapstructure:"limit"`
	PageSize  int    `mapstructure:"page_size"`
}

var configFile string

var rootCmd = &cobra.Command{
	Use:     "immich-aa",
	Short:   "Populate an Immich album with random memories",
	Version: Version,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}

		baseDate, err := parseDate(cfg.Date)
		if err != nil {
			return err
		}

		if err := validateConfig(cfg); err != nil {
			return err
		}

		client := immich.NewClient(cfg.ServerURL, cfg.APIKey)
		albumID := cfg.AlbumID
		if albumID == "" {
			albumID, err = findAlbumID(cmd.Context(), client, cfg.AlbumName)
			if err != nil {
				return err
			}
		}

		runCfg := app.Config{
			AlbumID:   albumID,
			BaseDate:  baseDate,
			Years:     cfg.Years,
			Threshold: cfg.Threshold,
			Limit:     cfg.Limit,
			PageSize:  cfg.PageSize,
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
		defer cancel()

		return app.Run(ctx, client, runCfg)
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", "config file (default: ~/.config/immich-aa/config.yaml)")
	rootCmd.Flags().String("server-url", "", "Immich server URL")
	rootCmd.Flags().String("api-key", "", "Immich API key")
	rootCmd.Flags().String("album-id", "", "Target album ID")
	rootCmd.Flags().String("album-name", "", "Target album name (used if album-id is empty)")
	rootCmd.Flags().String("date", "", "Base date in MMDD or YYYY-MM-DD (default: today)")
	rootCmd.Flags().Int("years", 0, "Number of years to include (including current year)")
	rootCmd.Flags().Int("threshold", 0, "Minimum number of assets to select from")
	rootCmd.Flags().Int("limit", 0, "Number of assets to add to album")
	rootCmd.Flags().Int("page-size", 0, "Page size for metadata search (max 1000)")

	bindFlag("server_url", rootCmd.Flags().Lookup("server-url"))
	bindFlag("api_key", rootCmd.Flags().Lookup("api-key"))
	bindFlag("album_id", rootCmd.Flags().Lookup("album-id"))
	bindFlag("album_name", rootCmd.Flags().Lookup("album-name"))
	bindFlag("date", rootCmd.Flags().Lookup("date"))
	bindFlag("years", rootCmd.Flags().Lookup("years"))
	bindFlag("threshold", rootCmd.Flags().Lookup("threshold"))
	bindFlag("limit", rootCmd.Flags().Lookup("limit"))
	bindFlag("page_size", rootCmd.Flags().Lookup("page-size"))
}

func bindFlag(key string, flag *pflag.Flag) {
	if flag == nil {
		return
	}
	_ = viper.BindPFlag(key, flag)
}

func initConfig() {
	viper.SetEnvPrefix("IMMICH_AA_")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	viper.AutomaticEnv()

	viper.SetDefault("server_url", "http://localhost:2283/api")
	viper.SetDefault("years", 2)
	viper.SetDefault("threshold", 1000)
	viper.SetDefault("limit", 200)
	viper.SetDefault("page_size", 1000)

	if configFile != "" {
		viper.SetConfigFile(configFile)
	} else {
		dir, err := defaultConfigDir()
		if err == nil {
			viper.AddConfigPath(dir)
		}
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
	}

	if err := viper.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			fmt.Fprintf(os.Stderr, "Failed to read config: %v\n", err)
		}
	}
}

func loadConfig() (Config, error) {
	cfg := Config{}
	if err := viper.Unmarshal(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func validateConfig(cfg Config) error {
	if cfg.ServerURL == "" {
		return errors.New("server_url is required")
	}
	if cfg.APIKey == "" {
		return errors.New("api_key is required")
	}
	if cfg.AlbumID == "" && cfg.AlbumName == "" {
		return errors.New("album_id or album_name is required")
	}
	if cfg.Years <= 0 {
		return errors.New("years must be greater than 0")
	}
	if cfg.Threshold <= 0 {
		return errors.New("threshold must be greater than 0")
	}
	if cfg.Limit <= 0 {
		return errors.New("limit must be greater than 0")
	}
	if cfg.Threshold < cfg.Limit {
		return errors.New("threshold must be greater than or equal to limit")
	}
	if cfg.PageSize <= 0 || cfg.PageSize > 1000 {
		return errors.New("page_size must be between 1 and 1000")
	}
	return nil
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), nil
	}

	if len(value) == 4 {
		parsed, err := time.ParseInLocation("0102", value, time.Local)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid date %q: %w", value, err)
		}
		now := time.Now()
		return time.Date(now.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local), nil
	}

	parsed, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", value, err)
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local), nil
}

func defaultConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "immich-aa"), nil
}

func findAlbumID(ctx context.Context, client *immich.Client, name string) (string, error) {
	albums, err := client.GetAllAlbums(ctx)
	if err != nil {
		return "", err
	}
	for _, album := range albums {
		if album.AlbumName == name {
			return album.ID, nil
		}
	}
	return "", fmt.Errorf("album %q not found", name)
}
