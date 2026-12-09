package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"manga_app/models"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MangaBookRequest struct {
	BookId        int     `json:"bookId" `
	BookName      string  `json:"bookName" required:"true"`
	PublisherName string  `json:"publisherName" required:"true"`
	Volume        int     `json:"volume" required:"true"`
	Stock         int     `json:"stock" required:"true"`
	Price         float64 `json:"price" required:"true"`
	Currency      string  `json:"currency" required:"true"`
	PresignedUrl  string  `json:"presignedUrl" required:"true"`
	ObjectKey     string  `json:"objectKey" required:"true"`
	ContentType   string  `json:"contentType" required:"true"`
	FilePath      string  `json:"filePath" required:"true"`
	Version       int     `json:"version"`
}

type MangaBookItemResponse struct {
	ID          int        `json:"id"`
	BookName    string     `json:"bookName"`
	Publisher   string     `json:"publisher"`
	Volume      int        `json:"volume"`
	Stock       int        `json:"stock"`
	Price       float64    `json:"price"`
	Currency    string     `json:"currency"`
	ObjectKey   string     `json:"objectKey"`
	ImageURL    string     `json:"imageUrl"`
	ContentType string     `json:"contentType"`
	CreatedDate time.Time  `json:"createdDate"`
	CreatedBy   string     `json:"createdBy"`
	UpdatedDate *time.Time `json:"updatedDate"`
	UpdatedBy   *string    `json:"updatedBy"`
}

type MangaBookHandler struct {
	db            *gorm.DB
	httpClient    *http.Client
	s3Client      *s3.Client
	presignClient *s3.PresignClient
	bucketName    string
}

func NewMangaBookHandler(db *gorm.DB, s3Client *s3.Client, bucketName string) *MangaBookHandler {
	return &MangaBookHandler{
		db: db,
		httpClient: &http.Client{
			Timeout: time.Second * 30,
		},
		s3Client:      s3Client,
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

	_, err := uploadFilePresignedURLToS3(c.Request.Context(), h.httpClient, inputReq.FilePath, inputReq.PresignedUrl, inputReq.ContentType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var param = models.MangaBooks{
		BookName:    inputReq.BookName,
		Publisher:   inputReq.PublisherName,
		Volume:      inputReq.Volume,
		Stock:       inputReq.Stock,
		Price:       inputReq.Price,
		Currency:    inputReq.Currency,
		ObjectKey:   inputReq.ObjectKey,
		ContentType: inputReq.ContentType,
		Version:     1,
		CreatedDate: time.Now(),
		CreatedBy:   "Administrator",
	}

	if err := h.db.WithContext(c.Request.Context()).Create(&param).Error; err != nil {
		slog.ErrorContext(c.Request.Context(), "failed to create manga book", slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create record"})
		return
	}

	c.JSON(http.StatusCreated, param)
}

func (h *MangaBookHandler) GetMangaBookHandler(c *gin.Context) {
	var books []models.MangaBooks
	if err := h.db.WithContext(c.Request.Context()).Find(&books).Error; err != nil {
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
			Price:       book.Price,
			Currency:    book.Currency,
			ObjectKey:   book.ObjectKey,
			ImageURL:    presignedUrl,
			ContentType: book.ContentType,
			CreatedDate: book.CreatedDate,
			CreatedBy:   book.CreatedBy,
			UpdatedDate: book.UpdatedDate,
			UpdatedBy:   book.UpdatedBy,
		})
	}

	c.JSON(http.StatusOK, response)
}

func (h *MangaBookHandler) GetMangaBooksByIdHandler(c *gin.Context) {
	idStr := c.Param("id")

	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "invalid parameter id format", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var param []models.MangaBooks
	if err := h.db.WithContext(c.Request.Context()).First(&param, id).Error; err != nil {
		if err.Error() == gorm.ErrRecordNotFound.Error() {
			slog.WarnContext(c.Request.Context(), "manga book not found", slog.Uint64("id", id), slog.String("error", err.Error()))
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}

		slog.ErrorContext(c.Request.Context(), "failed to query manga books", slog.Uint64("id", id), slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, param)
}

func (h *MangaBookHandler) PutMangaBooksHandler(c *gin.Context) {
	var req MangaBookRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		slog.WarnContext(c.Request.Context(), "failed to bind request", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := uploadFilePresignedURLToS3(c.Request.Context(), h.httpClient, req.FilePath, req.PresignedUrl, req.ContentType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var param models.MangaBooks
	if err := h.db.WithContext(c.Request.Context()).First(&param, "book_id = ?", req.BookId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.WarnContext(c.Request.Context(), "manga book not found", slog.Int("book_id", req.BookId))
			c.JSON(http.StatusNotFound, gin.H{"error": "manga book not found"})
			return
		}
		slog.ErrorContext(c.Request.Context(), "failed to query manga book", slog.Int("book_id", req.BookId), slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	result := h.db.WithContext(c.Request.Context()).
		Model(param).
		Where("book_id = ? AND version = ?", req.BookId, req.Version).
		Updates(map[string]any{
			"book_name":    req.BookName,
			"publisher":    req.PublisherName,
			"volume":       req.Volume,
			"stock":        req.Stock,
			"price":        req.Price,
			"currency":     req.Currency,
			"object_key":   req.ObjectKey,
			"content_type": req.ContentType,
			"version":      gorm.Expr("version + 1"),
			"updated_date": time.Now(),
			"updated_by":   "Administrator",
		})

	if result.Error != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update manga book", slog.Int("book_id", req.BookId), slog.String("error", result.Error.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update record"})
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Conflict or insufficient manga book; please reload and try again"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "manga book updated successfully",
	})

}

func (h *MangaBookHandler) PatchMangaBooksHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid parameter id format", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var reqPatch MangaBookRequest
	if err := c.ShouldBindJSON(&reqPatch); err != nil {
		slog.WarnContext(c.Request.Context(), "failed to bind request", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err = uploadFilePresignedURLToS3(c.Request.Context(), h.httpClient, reqPatch.FilePath, reqPatch.PresignedUrl, reqPatch.ContentType)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var param models.MangaBooks
	if err := h.db.WithContext(c.Request.Context()).First(&param, "book_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.WarnContext(c.Request.Context(), "manga book not found", slog.Uint64("book_id", id), slog.String("error", err.Error()))
			c.JSON(http.StatusNotFound, gin.H{"error": "manga book not found"})
		}

		slog.ErrorContext(c.Request.Context(), "failed to query manga book", slog.Uint64("book_id", id), slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	result := h.db.WithContext(c.Request.Context()).
		Model(param).
		Where("book_id = ?", id).
		Updates(map[string]any{
			"book_name":    reqPatch.BookName,
			"publisher":    reqPatch.PublisherName,
			"volume":       reqPatch.Volume,
			"stock":        reqPatch.Stock,
			"price":        reqPatch.Price,
			"currency":     reqPatch.Currency,
			"object_key":   reqPatch.ObjectKey,
			"content_type": reqPatch.ContentType,
			"version":      gorm.Expr("version + 1"),
			"updated_date": time.Now(),
			"updated_by":   "Administrator",
		})
	if result.Error != nil {
		slog.ErrorContext(c.Request.Context(), "failed to update manga book", slog.Int("book_id", reqPatch.BookId), slog.String("error", result.Error.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update record"})
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Conflict or insufficient manga book; please reload and try again"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "manga book updated successfully",
	})

}

func (h *MangaBookHandler) DeleteMangaBookByIdHandler(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "Invalid parameter id format", slog.String("error", err.Error()))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var param models.MangaBooks
	if err := h.db.WithContext(c.Request.Context()).First(&param, "book_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			slog.WarnContext(c.Request.Context(), "manga book not found", slog.Uint64("id", id), slog.String("error", err.Error()))
			c.JSON(http.StatusNotFound, gin.H{"error": "manga book not found"})
		}

		slog.ErrorContext(c.Request.Context(), "failed to query manga book", slog.Uint64("id", id), slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	if err := deleteS3Object(c.Request.Context(), h.s3Client, h.bucketName, param.ObjectKey); err != nil {
		slog.WarnContext(c.Request.Context(), "failed to delete object from s3", slog.Uint64("id", id), slog.String("error", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	result := h.db.WithContext(c.Request.Context()).Delete(&param, "book_id = ?", id)
	if result.Error != nil {
		slog.ErrorContext(c.Request.Context(), "failed to delete manga book by id", slog.Uint64("book_id", id), slog.String("error", result.Error.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal server error"})
		return
	}

	if result.RowsAffected == 0 {
		slog.WarnContext(c.Request.Context(), "not found manga book by id", slog.Uint64("book_id", id))
		c.JSON(http.StatusNotFound, gin.H{"error": "manga book not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Successfully deleted record"})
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

func uploadFilePresignedURLToS3(ctx context.Context, httpClient *http.Client, filePath string, presignURL string, contentType string) (string, error) {

	// PUT Request URL Image to AWS S3
	file, err := os.Open(filePath)
	if err != nil {
		slog.WarnContext(ctx, "failed to stat file", slog.String("error", err.Error()))
		return "", err
	}
	defer file.Close()

	// read filesize to custom contentLength for httpRequest
	fileInfo, err := file.Stat()
	if err != nil {
		slog.WarnContext(ctx, "failed to stat file", slog.String("file_path", filePath), slog.String("error", err.Error()))
		return "", err
	}

	// create HTTP PUT Request for send *os.File to Body
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPut, presignURL, file)
	if err != nil {
		slog.WarnContext(ctx, "failed to create PUT request", slog.String("error", err.Error()))
		return "", err
	}

	req.ContentLength = fileInfo.Size()
	resp, err := httpClient.Do(req)
	if err != nil {
		slog.WarnContext(ctx, "failed to upload file to S3 via presigned URL", slog.String("error", err.Error()))
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		err := fmt.Errorf("unexpected S3 status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
		slog.WarnContext(ctx, "S3 presigned upload rejected", slog.Int("status_code", resp.StatusCode), slog.String("error", err.Error()))
		return "", err
	}

	etag := strings.Trim(resp.Header.Get("ETag"), "\"")
	return etag, nil
}

func deleteS3Object(ctx context.Context, s3Client *s3.Client, bucketName string, objectKey string) error {
	if bucketName == "" || objectKey == "" {
		return fmt.Errorf("bucketName or objectKey must not be empty")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	_, err := s3Client.DeleteObject(reqCtx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(objectKey),
	})

	if err != nil {
		slog.WarnContext(reqCtx, "failed to delete object", slog.String("error", err.Error()))
		return fmt.Errorf("failed to delete object %s: %w", objectKey, err)
	}

	return nil
}
