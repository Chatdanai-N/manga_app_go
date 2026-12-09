package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"manga_app/app_config"
	"manga_app/aws"
	"manga_app/database"
	"manga_app/middleware"
	"manga_app/router"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

func main() {

	middleware.InitLogger()

	cfg, err := app_config.LoadConfig(".env")
	if err != nil {
		slog.Error("failed to load config ", "error", err)
		os.Exit(1)
	}

	database.DB, err = database.ConnectDatabase(cfg)
	if err != nil {
		slog.Error("database connect error", "error", err)
		os.Exit(1)
	}

	// config AWS S3 BUCKETS
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("Can't load AWS config ได้: %v", err)
	}

	// s3 client
	s3Client := s3.NewFromConfig(awsConfig)
	bucketName := os.Getenv("AWS_BUCKET_NAME")
	fmt.Println("initial test connection with AWS S3...")

	// 4. ทดสอบคำสั่งเบื้องต้น เช่น การดึงรายชื่อ Bucket ทั้งหมดในบัญชี
	output, err := s3Client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		log.Fatalf("connection failure investigate Access Key or policy: %v", err)
	}

	// 5. ถ้าสำเร็จ แสดงผลรายชื่อ Bucket ออกมา
	fmt.Println("connected to AWS S3!")
	fmt.Println("Bucket list on AWS Account:")
	for _, b := range output.Buckets {
		fmt.Printf(" - %s\n", *b.Name)
	}

	if bucketName != "" {
		fmt.Printf("Bucket on Manga App: %s\n", bucketName)
	}

	// SNS and SQS
	snsClient := sns.NewFromConfig(awsConfig)
	sqsClient := sqs.NewFromConfig(awsConfig)

	go aws.ConsumeSQS(ctx, database.DB, sqsClient, cfg.SQSQueueURL, 10)

	// Setup Router & Start Server
	r := router.SetupRouter(database.DB, cfg, s3Client, snsClient)

	// Setup Router & HTTP Server Structure
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	// Start Server ใน Goroutine เพื่อไม่ให้ Block Graceful Shutdown Signal
	go func() {
		slog.Info("server is starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server is stopping", "error", err)
			os.Exit(1)
		}
	}()

	//Graceful Shutdown Listener
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("shutting down server", "port", cfg.Port)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("server force to shutdown", "error", err)
	}
	slog.Info("server exited cleanly")
}
