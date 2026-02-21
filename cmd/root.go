package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	ServerURL        string `mapstructure:"server-url"`
	APIKey           string `mapstructure:"api-key"`
	AlbumID          string `mapstructure:"album-id"`
	AlbumName        string `mapstructure:"album-name"`
	Date             string `mapstructure:"date"`
	Years            int    `mapstructure:"years"`
	Threshold        int    `mapstructure:"threshold"`
	Limit            int    `mapstructure:"limit"`
	PageSize         int    `mapstructure:"page-size"`
	LogLevel         string `mapstructure:"log-level"`
	IncludeToday     bool   `mapstructure:"include-today"`
	IncludeYesterday bool   `mapstructure:"include-yesterday"`
	IncludeTomorrow  bool   `mapstructure:"include-tomorrow"`
}

var configFile string
var verbose bool

var rootCmd = &cobra.Command{
	Use:     "immich-aa",
	Short:   "Populate an Immich album with random memories",
	Version: Version,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}

		if verbose && !isDebugLevel(cfg.LogLevel) {
			cfg.LogLevel = "debug"
		}

		configureLogger(cfg.LogLevel)
		dumpConfig(cfg)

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
			AlbumID:          albumID,
			BaseDate:         baseDate,
			Years:            cfg.Years,
			Threshold:        cfg.Threshold,
			Limit:            cfg.Limit,
			PageSize:         cfg.PageSize,
			IncludeToday:     cfg.IncludeToday,
			IncludeYesterday: cfg.IncludeYesterday,
			IncludeTomorrow:  cfg.IncludeTomorrow,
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
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose logging (sets log-level=debug)")
	rootCmd.Flags().String("server-url", "", "Immich server URL")
	rootCmd.Flags().String("api-key", "", "Immich API key")
	rootCmd.Flags().String("album-id", "", "Target album ID")
	rootCmd.Flags().String("album-name", "", "Target album name (used if album-id is empty)")
	rootCmd.Flags().String("date", "", "Base date in MMDD or YYYY-MM-DD (default: today)")
	rootCmd.Flags().Int("years", 0, "Number of years to include (including current year)")
	rootCmd.Flags().Int("threshold", 0, "Minimum number of assets to select from")
	rootCmd.Flags().Int("limit", 0, "Number of assets to add to album")
	rootCmd.Flags().Int("page-size", 0, "Page size for metadata search (max 1000)")
	rootCmd.Flags().String("log-level", "", "Log level (debug, info, warn, error)")
	rootCmd.Flags().Bool("include-today", false, "Include all assets from this day-of-year across any year")
	rootCmd.Flags().Bool("include-yesterday", false, "Include all assets from yesterday's day-of-year across any year")
	rootCmd.Flags().Bool("include-tomorrow", false, "Include all assets from tomorrow's day-of-year across any year")

	bindFlag("server-url", rootCmd.Flags().Lookup("server-url"))
	bindFlag("api-key", rootCmd.Flags().Lookup("api-key"))
	bindFlag("album-id", rootCmd.Flags().Lookup("album-id"))
	bindFlag("album-name", rootCmd.Flags().Lookup("album-name"))
	bindFlag("date", rootCmd.Flags().Lookup("date"))
	bindFlag("years", rootCmd.Flags().Lookup("years"))
	bindFlag("threshold", rootCmd.Flags().Lookup("threshold"))
	bindFlag("limit", rootCmd.Flags().Lookup("limit"))
	bindFlag("page-size", rootCmd.Flags().Lookup("page-size"))
	bindFlag("log-level", rootCmd.Flags().Lookup("log-level"))
	bindFlag("include-today", rootCmd.Flags().Lookup("include-today"))
	bindFlag("include-yesterday", rootCmd.Flags().Lookup("include-yesterday"))
	bindFlag("include-tomorrow", rootCmd.Flags().Lookup("include-tomorrow"))

	rootCmd.AddCommand(versionCmd())
}

func bindFlag(key string, flag *pflag.Flag) {
	if flag == nil {
		return
	}
	_ = viper.BindPFlag(key, flag)
}

func initConfig() {
	viper.SetEnvPrefix("IMMICH_AA")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()

	viper.SetDefault("server-url", "http://localhost:2283/api")
	viper.SetDefault("years", 2)
	viper.SetDefault("threshold", 1000)
	viper.SetDefault("limit", 200)
	viper.SetDefault("page-size", 1000)
	viper.SetDefault("log-level", "info")
	viper.SetDefault("include-today", true)
	viper.SetDefault("include-yesterday", false)
	viper.SetDefault("include-tomorrow", false)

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
	if _, ok := parseLogLevel(cfg.LogLevel); !ok {
		return fmt.Errorf("invalid log_level %q", cfg.LogLevel)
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
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "immich-aa"), nil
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

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Println(Version)
		},
	}
}

func configureLogger(levelName string) {
	level, ok := parseLogLevel(levelName)
	if !ok {
		level = slog.LevelInfo
	}

	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(handler))
}

func parseLogLevel(levelName string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(levelName)) {
	case "debug":
		return slog.LevelDebug, true
	case "info", "":
		return slog.LevelInfo, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

func isDebugLevel(levelName string) bool {
	level, ok := parseLogLevel(levelName)
	if !ok {
		return false
	}
	return level <= slog.LevelDebug
}

func dumpConfig(cfg Config) {
	slog.Debug("config",
		"server_url", cfg.ServerURL,
		"album_id", cfg.AlbumID,
		"album_name", cfg.AlbumName,
		"date", cfg.Date,
		"years", cfg.Years,
		"threshold", cfg.Threshold,
		"limit", cfg.Limit,
		"page_size", cfg.PageSize,
		"log_level", cfg.LogLevel,
		"include_today", cfg.IncludeToday,
		"include_yesterday", cfg.IncludeYesterday,
		"include_tomorrow", cfg.IncludeTomorrow,
		"api_key_set", cfg.APIKey != "",
	)
}
