package config

import "os"

type Config struct {
	Addr               string
	DatabaseURL        string
	JWTSecret          string
	SlotNamespaceUUID  string
	ConferenceMockMode string
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Load() Config {
	return Config{
		Addr:               getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		JWTSecret:          getenv("JWT_SECRET", "dev-jwt-secret-change-me"),
		SlotNamespaceUUID:  getenv("SLOT_NAMESPACE_UUID", "6ba7b810-9dad-11d1-80b4-00c04fd430c8"),
		ConferenceMockMode: getenv("CONFERENCE_MOCK_MODE", "ok"),
	}
}
