package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

type Remote struct {
	Host          string `toml:"host"`
	Port          int    `toml:"port"`
	Path          string `toml:"path"`
	SSHKey        string `toml:"ssh_key"`
	VerifyHostKey *bool  `toml:"verify_host_key"`
}

type Sync struct {
	Exclude   []string `toml:"exclude"`
	GitIgnore bool     `toml:"gitignore"`
}

type Tools struct {
	Required []string `toml:"required"`
	Optional []string `toml:"optional"`
}

type Env struct {
	Pass []string          `toml:"pass"`
	Set  map[string]string `toml:"set"`
}

type Build struct {
	Command   string   `toml:"command"`
	Artifacts []string `toml:"artifacts"`
}

type Serve struct {
	Command string `toml:"command"`
	Ports   []int  `toml:"ports"`
}

type Run struct {
	Command string `toml:"command"`
}

type Profile struct {
	Remote Remote `toml:"remote"`
	Sync   Sync   `toml:"sync"`
	Tools  Tools  `toml:"tools"`
	Env    Env    `toml:"env"`
	Build  Build  `toml:"build"`
	Serve  Serve  `toml:"serve"`
	Run    Run    `toml:"run"`
}

type Config struct {
	EnvFile  string             `toml:"env_file"`
	Remote   Remote             `toml:"remote"`
	Sync     Sync               `toml:"sync"`
	Tools    Tools              `toml:"tools"`
	Env      Env                `toml:"env"`
	Build    Build              `toml:"build"`
	Serve    Serve              `toml:"serve"`
	Run      Run                `toml:"run"`
	Profiles map[string]Profile `toml:"profiles"`

	User string
	Host string
}

func (cfg *Config) RemoteKey() string {
	return cfg.Remote.Host + ":" + cfg.Remote.Path
}

func (cfg *Config) applyProfile(p Profile) {
	mergeNonZero(reflect.ValueOf(cfg).Elem(), reflect.ValueOf(p))
}

func mergeNonZero(dst, src reflect.Value) {
	srcType := src.Type()
	for i := 0; i < srcType.NumField(); i++ {
		field := dst.FieldByName(srcType.Field(i).Name)
		if !field.IsValid() || !field.CanSet() {
			continue
		}

		value := src.Field(i)
		if value.Kind() == reflect.Struct {
			mergeNonZero(field, value)
			continue
		}
		if !value.IsZero() {
			field.Set(value)
		}
	}
}

func Load(profile string) (*Config, error) {
	tomlPath, err := find()
	if err != nil {
		return nil, err
	}

	var cfg Config
	if _, err := toml.DecodeFile(tomlPath, &cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", tomlPath, err)
	}

	if profile != "" {
		p, ok := cfg.Profiles[profile]
		if !ok {
			return nil, fmt.Errorf("profile %q not found in %s", profile, tomlPath)
		}
		cfg.applyProfile(p)
	}

	if cfg.Sync.GitIgnore {
		gitignorePath := filepath.Join(filepath.Dir(tomlPath), ".gitignore")
		if patterns, err := parseGitIgnore(gitignorePath); err == nil {
			cfg.Sync.Exclude = append(cfg.Sync.Exclude, patterns...)
		}
	}

	if cfg.EnvFile != "" {
		envPath := cfg.EnvFile
		if !filepath.IsAbs(envPath) {
			envPath = filepath.Join(filepath.Dir(tomlPath), envPath)
		}
		if err := loadEnvFile(envPath); err != nil {
			return nil, fmt.Errorf("env_file %s: %w", cfg.EnvFile, err)
		}
	}

	expand(&cfg)

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func parseGitIgnore(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var patterns []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		line = strings.TrimPrefix(line, "/")
		line = strings.TrimSuffix(line, "/")
		if line != "" {
			patterns = append(patterns, line)
		}
	}
	return patterns, scanner.Err()
}

func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v) //nolint:errcheck
		}
	}
	return scanner.Err()
}

func find() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "shtl.toml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("no shtl.toml found (searched up from %s)", dir)
}

func expand(cfg *Config) {
	e := os.ExpandEnv
	cfg.Remote.Host = e(cfg.Remote.Host)
	cfg.Remote.Path = e(cfg.Remote.Path)
	cfg.Remote.SSHKey = e(cfg.Remote.SSHKey)
	cfg.Build.Command = e(cfg.Build.Command)
	cfg.Serve.Command = e(cfg.Serve.Command)
	cfg.Run.Command = e(cfg.Run.Command)
	for i, v := range cfg.Build.Artifacts {
		cfg.Build.Artifacts[i] = e(v)
	}
	for k, v := range cfg.Env.Set {
		cfg.Env.Set[k] = e(v)
	}
}

func (cfg *Config) validate() error {
	if cfg.Remote.Host == "" {
		return fmt.Errorf("remote.host is required")
	}
	if cfg.Remote.Path == "" {
		return fmt.Errorf("remote.path is required")
	}

	parts := strings.SplitN(cfg.Remote.Host, "@", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("remote.host must be in user@host format, got %q", cfg.Remote.Host)
	}
	cfg.User = parts[0]
	cfg.Host = parts[1]

	if cfg.Remote.Port == 0 {
		cfg.Remote.Port = 22
	}

	if cfg.Remote.VerifyHostKey == nil {
		t := true
		cfg.Remote.VerifyHostKey = &t
	}

	return nil
}

func ExpandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
