package env

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// LoadEnv loads environment variables from .env and .env.{APP_ENV} files.
func LoadEnv() {
	mainEnv, appEnv := EnvFilePaths()

	// Try loading .env
	_ = godotenv.Load(mainEnv)

	// Try loading .env.{env}
	_ = godotenv.Load(appEnv)
}

// GetAppEnv returns the current application environment (APP_ENV), defaulting to "development".
func GetAppEnv() string {
	env := os.Getenv("APP_ENV")
	if env == "" {
		return "development"
	}
	return env
}

// EnvFilePaths returns the path to the main .env file and the environment-specific .env file.
func EnvFilePaths() (string, string) {
	baseDir := envBaseDir()
	env := GetAppEnv()

	mainParams := filepath.Join(baseDir, ".env")
	envParams := filepath.Join(baseDir, fmt.Sprintf(".env.%s", env))

	return mainParams, envParams
}

// GetServiceCredentials returns the configured service client ID and secret.
func GetServiceCredentials() (string, string) {
	return os.Getenv("SERVICE_CLIENT_ID"), os.Getenv("SERVICE_CLIENT_SECRET")
}

// RequireServiceCredentials returns the service credentials or an error if they are missing.
func RequireServiceCredentials() (string, string, error) {
	id, secret := GetServiceCredentials()
	if id == "" || secret == "" {
		return "", "", fmt.Errorf("service credentials not configured")
	}
	return id, secret, nil
}

// UpdateEnvFile updates the specified .env file with the given key-value pairs.
func UpdateEnvFile(path string, updates map[string]string) error {
	// 1. Load existing
	current, err := godotenv.Read(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read env files: %w", err)
	}
	if current == nil {
		current = make(map[string]string)
	}

	// 2. Update
	for k, v := range updates {
		current[k] = v
	}

	// 3. Write back
	return writePrivate(path, current)
}

// envFileMode keeps the file to the service's user: it holds the client secret.
const envFileMode = 0o600

// writePrivate writes values to path, readable by its owner only, also when the file was readable by others before. It leaves the folder
// alone (storage.WriteAtomic would tighten it): the file lies beside the program, in a folder that others use too.
func writePrivate(path string, values map[string]string) (err error) {
	content, err := godotenv.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode env file: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, envFileMode)
	if err != nil {
		return fmt.Errorf("open env file: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close env file: %w", closeErr)
		}
	}()
	// The mode comes first, so the new secret is never in a file that others can read; the old content goes only after that worked.
	if err := f.Chmod(envFileMode); err != nil {
		return fmt.Errorf("make env file private: %w", err)
	}
	if err := f.Truncate(0); err != nil {
		return fmt.Errorf("empty env file: %w", err)
	}
	if _, err := f.WriteString(content + "\n"); err != nil {
		return fmt.Errorf("write env file: %w", err)
	}
	return f.Sync()
}

func envBaseDir() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
			return filepath.Dir(resolved)
		}
		return filepath.Dir(exe)
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}
