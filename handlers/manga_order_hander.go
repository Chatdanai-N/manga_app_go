package handlers

import (
	"encoding/json"
	"log/slog"
	"manga_app/models"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MangaOrderRequest struct {
	IdempotencyKey string `json:"idempotency_key" required:"true"`
	Username       string `json:"username" required:"true"`
	PaymentType    string `json:"payment_type" required:"true"`
	Items          []struct {
		BookID   int `json:"book_id"`
		Quantity int `json:"quantity"`
	} `json:"items" required:"true"`
}

type MangaOrderHandler struct {
	db          *gorm.DB
	snsClient   *sns.Client
	SNSTopicARN string
}

func NewMangaOrderHandler(db *gorm.DB, snsClient *sns.Client, SNSTopicARN string) *MangaOrderHandler {
	return &MangaOrderHandler{
		db,
		snsClient,
		SNSTopicARN,
	}
}

func (h *MangaOrderHandler) CreateMangaOrderHandler(c *gin.Context) {
	var req MangaOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		slog.WarnContext(c.Request.Context(), "Failed to bind JSON body: %s", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var bookStock []models.MangaBooks
	// check  book stock
	for _, item := range req.Items {
		if err := h.db.WithContext(c.Request.Context()).Where("book_id = ? and stock >= ?", item.BookID, item.Quantity).First(&bookStock).Error; err != nil {
			if err.Error() == gorm.ErrRecordNotFound.Error() {
				slog.WarnContext(c.Request.Context(), "manga book not found ", slog.Int("book_id", item.BookID))
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			slog.ErrorContext(c.Request.Context(), "Failed to find manga book with id %d: %s", item.BookID, err.Error())
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	// prepare payload push data to sns
	body, err := json.Marshal(req)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to marshal body: %s", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	input := &sns.PublishInput{
		TopicArn:               aws.String(h.SNSTopicARN),
		Message:                aws.String(string(body)),
		MessageGroupId:         aws.String(req.Username),
		MessageDeduplicationId: aws.String(req.IdempotencyKey),
	}

	output, err := h.snsClient.Publish(c.Request.Context(), input)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "Failed to publish body: %s", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":   "Order created successfully",
		"messageId": output.MessageId,
	})
}
