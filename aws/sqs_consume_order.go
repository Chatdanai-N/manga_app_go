package aws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"manga_app/models"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"gorm.io/gorm"
)

type OrderItem struct {
	BookId   int `json:"book_id"`
	Quantity int `json:"quantity"`
}

type OrderPayload struct {
	IdempotencyKey string      `json:"idempotency_key"`
	Username       string      `json:"username"`
	PaymentType    string      `json:"payment_type"`
	Items          []OrderItem `json:"items"`
}

type snsEnvelope struct {
	Type    string `json:"Type"`
	Message string `json:"Message"`
}

func ConsumeSQS(ctx context.Context, db *gorm.DB, sqsClient *sqs.Client, sqsQueueURL string, workerCount int) {

	// 1. create worker Goroutines
	msgCh := make(chan types.Message, workerCount)
	var wg sync.WaitGroup
	for i := range workerCount {
		wg.Add(1)
		go func(workerId int) {
			defer wg.Done()
			for msg := range msgCh {
				processMessage(ctx, db, sqsClient, sqsQueueURL, msg)
				slog.InfoContext(ctx, "processed message successfully")
			}
		}(i)
	}

	for {
		if ctx.Err() != nil {
			close(msgCh)
			wg.Wait()
			return
		}

		out, err := sqsClient.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(sqsQueueURL),
			MaxNumberOfMessages: 10,
			WaitTimeSeconds:     10,
		})

		if err != nil {
			if ctx.Err() != nil {
				close(msgCh)
				wg.Wait()
				return
			}
			slog.ErrorContext(ctx, "receive message error: %v", err)
			time.Sleep(1 * time.Second)
			continue
		}

		for _, msg := range out.Messages {
			select {
			case msgCh <- msg:
			case <-ctx.Done():
				close(msgCh)
				wg.Wait()
				return
			}
		}
	}

}

func processMessage(ctx context.Context, db *gorm.DB, sqsClient *sqs.Client, sqsQueueURL string, message types.Message) {

	jobCtx, cancel := context.WithTimeout(context.Background(), time.Second*60)
	defer cancel()

	payload, err := decodeSQSOrderMessage(message)
	if err != nil {
		slog.ErrorContext(jobCtx, "processing decode SQSOrderMessage failed", slog.Any("error", err))
		//  delete message or send to DeadLetterQueue
		return
	}
	// create order
	err = db.WithContext(jobCtx).Transaction(func(tx *gorm.DB) error {
		for _, orderItem := range payload.Items {

			// cutoff stock
			result := tx.Model(&models.MangaBooks{}).
				Where("book_id = ? and stock >= ?", orderItem.BookId, orderItem.Quantity).
				Updates(map[string]any{
					"stock":        gorm.Expr("stock - ?", orderItem.Quantity),
					"updated_date": time.Now(),
					"updated_by":   "System",
				})

			if result.Error != nil {
				slog.ErrorContext(jobCtx, "failed to update mango book stock ", slog.Int("book_id", orderItem.BookId), slog.Any("Error", result.Error))
				return fmt.Errorf("failed to update manga book stock (book_id=%d): %w", orderItem.BookId, result.Error)
			}

			if result.RowsAffected == 0 {
				slog.ErrorContext(jobCtx, "insufficient stock for manga book",
					slog.Int("book_id", orderItem.BookId), slog.Any("quantity ", orderItem.Quantity))
				return fmt.Errorf("insufficient stock for manga book (book_id=%d)", orderItem.BookId)
			}

			var mangaOrder = models.MangaOrders{
				IdempotencyKey: payload.IdempotencyKey,
				Username:       payload.Username,
				BookId:         orderItem.BookId,
				Quantity:       orderItem.Quantity,
				OrderDate:      time.Now(),
				OrderStatus:    "P",
				PaymentType:    payload.PaymentType,
				PaymentStatus:  "P",
			}

			if err := tx.Omit("order_id").Create(&mangaOrder).Error; err != nil {
				slog.ErrorContext(jobCtx, "failed create manga order", slog.Int("book_id", orderItem.BookId), slog.String("idempotency_key", payload.IdempotencyKey), slog.Any("error", err))
				return fmt.Errorf("failed to create manga order (book_id=%d)", orderItem.BookId)
			}
		}
		return nil
	})

	if err != nil {
		slog.ErrorContext(jobCtx, "fulfill order transaction failed", slog.String("idempotency_key", payload.IdempotencyKey), slog.Any("error", err))
		return
	}

	if _, err := deleteSQSMessage(jobCtx, sqsClient, sqsQueueURL, message); err != nil {
		slog.ErrorContext(jobCtx, "delete SQS Message Error failed", err)
		return
	}

	_ = ctx
}

func decodeSQSOrderMessage(msg types.Message) (OrderPayload, error) {
	raw := aws.ToString(msg.Body)
	if raw == "" {
		return OrderPayload{}, errors.New("SQS Message body is empty")
	}

	var env snsEnvelope
	bodyToParse := raw
	if err := json.Unmarshal([]byte(raw), &env); err == nil && env.Message != "" {
		bodyToParse = env.Message
	}

	var payload OrderPayload
	if err := json.Unmarshal([]byte(bodyToParse), &payload); err != nil {
		return OrderPayload{}, fmt.Errorf("unmarshal order json:%w", err)
	}
	return payload, nil
}

func deleteSQSMessage(context context.Context, sqsClient *sqs.Client, sqsQueueURL string, message types.Message) (*sqs.DeleteMessageOutput, error) {
	d, err := sqsClient.DeleteMessage(context, &sqs.DeleteMessageInput{
		QueueUrl:      &sqsQueueURL,
		ReceiptHandle: message.ReceiptHandle,
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}
