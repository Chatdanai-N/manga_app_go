package app_config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DbSearchPath  string
	Port          string
	JWTSecret     string
	AWSBucketName string
	AWSRegion     string
	SNSTopicARN   string
	SQSQueueURL   string
}

func LoadConfig(filenames ...string) (*Config, error) {

	if len(filenames) > 0 {
		_ = godotenv.Load(filenames...)
	} else {
		_ = godotenv.Load() // หาไฟล์ .env ที่ Root directory ตามปกติ
	}

	cfg := &Config{
		DBHost:        os.Getenv("DB_HOST"),
		DBPort:        os.Getenv("DB_PORT"),
		DBUser:        os.Getenv("DB_USER"),
		DBPassword:    os.Getenv("DB_PASSWORD"),
		DBName:        os.Getenv("DB_NAME"),
		DbSearchPath:  os.Getenv("DB_SEARCH_PATH"),
		Port:          os.Getenv("PORT"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		AWSBucketName: os.Getenv("AWS_BUCKET_NAME"),
		AWSRegion:     os.Getenv("AWS_REGION"),
		SNSTopicARN:   os.Getenv("SNS_TOPIC_ARN"),
		SQSQueueURL:   os.Getenv("SQS_QUEUE_URL"),
	}

	if cfg.DBHost == "" {
		return nil, errors.New("DB_HOST environment variable is required")
	}
	if cfg.JWTSecret == "" {
		return nil, errors.New("DB_JWT_SECERT environment variable is required")
	}

	return cfg, nil
}
