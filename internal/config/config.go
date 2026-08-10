package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config contains global execution defaults and authentication settings.
type Config struct {
	User           string
	Password       string
	Port           int
	Identity       string
	KnownHosts     string
	Concurrency    int
	Timeout        time.Duration
	ConnectTimeout time.Duration
	LogDir         string
}

func Defaults() Config {
	return Config{Port: 22, Concurrency: 20, Timeout: 30 * time.Second, ConnectTimeout: 10 * time.Second, LogDir: "tmp", KnownHosts: defaultKnownHosts()}
}

// Load merges defaults, an optional key/value file, and environment variables.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path != "" {
		values, err := ParseFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, err
		}
		if err == nil {
			if err := apply(&cfg, values); err != nil {
				return Config{}, fmt.Errorf("config file %s: %w", path, err)
			}
		}
	}
	values := map[string]string{}
	for _, key := range canonicalKeys {
		if value, ok := os.LookupEnv(key); ok {
			values[key] = value
		}
	}
	if err := apply(&cfg, values); err != nil {
		return Config{}, fmt.Errorf("environment: %w", err)
	}
	return cfg, cfg.Validate()
}

var aliases = map[string]string{
	"remote_ssh_user":      "FSSH_USER",
	"remote_ssh_user_pass": "FSSH_PASSWORD",
}

var canonicalKeys = []string{"FSSH_USER", "FSSH_PASSWORD", "FSSH_PORT", "FSSH_IDENTITY", "FSSH_KNOWN_HOSTS", "FSSH_CONCURRENCY", "FSSH_TIMEOUT", "FSSH_CONNECT_TIMEOUT", "FSSH_LOG_DIR"}

func ParseFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", lineNumber)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if canonical, ok := aliases[key]; ok {
			key = canonical
		}
		if !isCanonical(key) {
			return nil, fmt.Errorf("line %d: unknown key %q", lineNumber, key)
		}
		parsed, err := parseScalar(value)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNumber, err)
		}
		values[key] = parsed
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	return values, nil
}

func parseScalar(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if value[0] == '\'' {
		if len(value) < 2 || value[len(value)-1] != '\'' {
			return "", errors.New("unterminated quoted value")
		}
		return value[1 : len(value)-1], nil
	}
	if value[0] == '"' {
		parsed, err := strconv.Unquote(value)
		if err != nil {
			return "", fmt.Errorf("invalid quoted value: %w", err)
		}
		return parsed, nil
	}
	if strings.Contains(value, string([]byte{36, 40})) || strings.ContainsAny(value, "`;") {
		return "", errors.New("shell expressions are not allowed")
	}
	if strings.ContainsAny(value, " \t") {
		return "", errors.New("unquoted values cannot contain whitespace")
	}
	return value, nil
}

func apply(cfg *Config, values map[string]string) error {
	var err error
	for key, value := range values {
		switch key {
		case "FSSH_USER":
			cfg.User = value
		case "FSSH_PASSWORD":
			cfg.Password = value
		case "FSSH_PORT":
			cfg.Port, err = strconv.Atoi(value)
		case "FSSH_IDENTITY":
			cfg.Identity = expandHome(value)
		case "FSSH_KNOWN_HOSTS":
			cfg.KnownHosts = expandHome(value)
		case "FSSH_CONCURRENCY":
			cfg.Concurrency, err = strconv.Atoi(value)
		case "FSSH_TIMEOUT":
			cfg.Timeout, err = time.ParseDuration(value)
		case "FSSH_CONNECT_TIMEOUT":
			cfg.ConnectTimeout, err = time.ParseDuration(value)
		case "FSSH_LOG_DIR":
			cfg.LogDir = value
		}
		if err != nil {
			return fmt.Errorf("%s=%q: %w", key, value, err)
		}
	}
	return nil
}

func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	if c.Concurrency < 1 {
		return errors.New("concurrency must be positive")
	}
	if c.Timeout <= 0 || c.ConnectTimeout <= 0 {
		return errors.New("timeouts must be positive")
	}
	if c.LogDir == "" {
		return errors.New("log directory cannot be empty")
	}
	return nil
}

func isCanonical(key string) bool {
	for _, candidate := range canonicalKeys {
		if key == candidate {
			return true
		}
	}
	return false
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	return path
}

func defaultKnownHosts() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ssh", "known_hosts")
	}
	return filepath.Join(".ssh", "known_hosts")
}
