package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"
)

const (
	MaxConfigBytes = 64 << 10
	ConfigVersion  = 1
)

var (
	ErrUnsupportedConfigVersion = errors.New("unsupported config schema version")
	ErrInvalidConfig            = errors.New("invalid configuration")
)

type rawConfig struct {
	Version    int    `json:"version"`
	ListenAddr string `json:"listen_addr"`
	DataDir    string `json:"data_dir"`
}

// Config holds validated runtime settings constructed once at startup (ADP-24).
type Config struct {
	ListenAddr        string
	DataDir           string
	SigningSecret     []byte
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
}

// String redacts SigningSecret while retaining safe operational fields (SEC-13).
func (c Config) String() string {
	return fmt.Sprintf("Config{ListenAddr:%q, DataDir:%q, SigningSecret:<redacted>}", c.ListenAddr, c.DataDir)
}

// GoString redacts SigningSecret for %#v formatting (SEC-13).
func (c Config) GoString() string { return c.String() }

// LogValue redacts SigningSecret for log/slog (SEC-13).
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("listen_addr", c.ListenAddr),
		slog.String("data_dir", c.DataDir),
		slog.String("signing_secret", "<redacted>"),
	)
}

// LoadConfigFromDir reads an optional config.json from an explicit rootDir with env overrides (ADP-24, BP-27).
func LoadConfigFromDir(rootDir string, getenv func(string) string) (Config, error) {
	cfg := Config{
		ListenAddr:        "127.0.0.1:8080",
		ReadHeaderTimeout: 5 * time.Second,
		ShutdownTimeout:   15 * time.Second,
	}
	if rootDir != "" {
		root, err := os.OpenRoot(rootDir)
		if err != nil {
			return Config{}, fmt.Errorf("open config dir: %w", err)
		}
		defer func() { _ = root.Close() }()
		f, err := root.Open("config.json")
		if err == nil {
			defer func() { _ = f.Close() }()
			data, readErr := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
			if readErr != nil {
				return Config{}, fmt.Errorf("read config file: %w", readErr)
			}
			if len(data) > MaxConfigBytes {
				return Config{}, ErrInvalidConfig
			}
			var raw rawConfig
			if decErr := json.Unmarshal(data, &raw); decErr != nil {
				return Config{}, ErrInvalidConfig
			}
			if raw.Version != ConfigVersion {
				return Config{}, ErrUnsupportedConfigVersion
			}
			if raw.ListenAddr != "" {
				cfg.ListenAddr = raw.ListenAddr
			}
			if raw.DataDir != "" {
				cfg.DataDir = raw.DataDir
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("open config.json: %w", err)
		}
	}
	if addr := getenv("APP_HTTP_ADDR"); addr != "" {
		cfg.ListenAddr = addr
	}
	if dir := getenv("APP_DATA_DIR"); dir != "" {
		cfg.DataDir = dir
	}
	if secret := getenv("APP_SIGNING_SECRET"); secret != "" {
		cfg.SigningSecret = []byte(secret)
	}
	if cfg.ListenAddr == "" {
		return Config{}, ErrInvalidConfig
	}
	return cfg, nil
}
