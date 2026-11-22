package handlers

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"manga_app/models"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MangaBookRequest struct {
	BookName      string `json:"bookName" required:"true"`
	PublisherName string `json:"publisherName" required:"true"`
	Volume        int    `json:"volume" required:"true"`
	Stock         int    `json:"stock" required:"true"`
	PresignedUrl  string `json:"presignedUrl" required:"true"`
	ObjectKey     string `json:"objectKey" required:"true"`
	FilePath      string `json:"filePath" required:"true"`
}

type MangaBookItemResponse struct {
	ID          int        `json:"id"`
	BookName    string     `json:"bookName"`
	Publisher   string     `json:"publisher"`
	Volume      int        `json:"volume"`
	Stock       int        `json:"stock"`
	ObjectKey   string     `json:"objectKey"`
	ImageURL    string     `json:"imageUrl"`
	CreatedDate time.Time  `json:"createdDate"`
	CreatedBy   string     `json:"createdBy"`
	UpdatedDate *time.Time `json:"updatedDate"`
	UpdatedBy   *string    `json:"updatedBy"`
}

type MangaBookHandler struct {
	db            *gorm.DB
	httpClient    *http.Client
	presignClient *s3.PresignClient
	bucketName    string
}

func NewMangaBookHandler(db *gorm.DB, s3Client *s3.Client, bucketName string) *MangaBookHandler {
	return &MangaBookHandler{
		db: db,
		httpClient: &http.Client{
			Timeout: time.Second * 30,
		},
		presignClient: s3.NewPresignClient(s3Client),
		bucketName:    bucketName,
	}
}

func (h *MangaBookHandler) CreateMangaBookHandler(c *gin.Context) {
	var inputReq MangaBookRequest
	if err := c.ShouldBindJSON(&inputReq); err != nil {
		slog.WarnContext(c.Request.Context(), "invalid Body Request", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// PUT Request URL Image to AWS S3
	file, err := os.Open(inputReq.FilePath)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to open file", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	defer file.Close()

	// read filesize to custom contentLength for httpRequest
	fileInfo, err := file.Stat()
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to stat file", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// create HTTP PUT Request for send *os.File to Body
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, inputReq.PresignedUrl, file)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "failed to create PUT request", slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create PUT request: %v", err)})
		return
	}

	req.ContentLength = fileInfo.Size()
	resp, err := h.httpClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("failed to upload to S3: %v", err)})
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{
			"error":       "S3 rejected upload ",
			"s3Status":    resp.Status,
			"s3Body":      string(respBody),
			"fileSizeBtn": fileInfo.Size(),
		})
		return
	}

	var param = models.MangaBooks{
		BookName:    inputReq.BookName,
		Publisher:   inputReq.PublisherName,
		Volume:      inputReq.Volume,
		Stock:       inputReq.Stock,
		ObjectKey:   inputReq.ObjectKey,
		CreatedDate: time.Now(),
		CreatedBy:   "Administrator",
	}

	if err := h.db.Create(&param).Error; err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to create manga book", slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create record"})
		return
	}

	c.JSON(http.StatusCreated, param)
}

func (h *MangaBookHandler) GetMangaBookHandler(c *gin.Context) {
	var books []models.MangaBooks
	if err := h.db.Find(&books).Error; err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to query manga book", slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	response := make([]MangaBookItemResponse, 0, len(books))
	for _, book := range books {
		var presignedUrl string
		if book.ObjectKey != "" {
			url, err := GeneratePresignedGetURL(
				c.Request.Context(),
				h.presignClient,
				h.bucketName,
				book.ObjectKey,
				15*time.Minute,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate image URL"})
				return
			}
			presignedUrl = url
		}

		response = append(response, MangaBookItemResponse{
			ID:          book.BookId,
			BookName:    book.BookName,
			Publisher:   book.Publisher,
			Volume:      book.Volume,
			Stock:       book.Stock,
			ObjectKey:   book.ObjectKey,
			ImageURL:    presignedUrl,
			CreatedDate: book.CreatedDate,
			CreatedBy:   book.CreatedBy,
			UpdatedDate: book.UpdatedDate,
			UpdatedBy:   book.UpdatedBy,
		})
	}

	c.JSON(http.StatusOK, response)
}

func GeneratePresignedGetURL(ctx context.Context, presignClient *s3.PresignClient, bucketName string, objectKey string, expires time.Duration) (string, error) {

	if objectKey == "" {
		return "", fmt.Errorf("objectKey must not be empty")
	}

	if expires <= 0 {
		expires = 15 * time.Minute
	}

	presignedReq, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(objectKey),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expires
	})
	if err != nil {
		return "", fmt.Errorf("failed to presign get object: %w", err)
	}

	return presignedReq.URL, nil
}
