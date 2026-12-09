package handlers

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
)

type PresignRequest struct {
	FileName    string `json:"fileName" binding:"required"`
	ContentType string `json:"contentType" binding:"required"`
	FolderPath  string `json:"folderPath" binding:"required"`
}

type PresignResponse struct {
	PresignedURL  string `json:"presignedURL"`  // ให้ Frontend ยิง PUT มาที่ลิงก์นี้
	ObjectKey     string `json:"objectKey"`     // Path ใน S3 (เก็บลง DB หรือใช้ประกอบ URL ได้)
	FileAccessURL string `json:"fileAccessUrl"` // ลิงก์สำหรับเปิดดูรูปหลังอัปโหลดเสร็จ
	ExpiresInSec  int    `json:"expiresInSec"`  // อายุลิงก์เป็นวินาที
}

type UploadHandler struct {
	presignClient *s3.PresignClient
	bucketName    string
	region        string
}

func NewUploadHandler(s3Client *s3.Client, bucketName string, region string) *UploadHandler {
	return &UploadHandler{
		presignClient: s3.NewPresignClient(s3Client),
		bucketName:    bucketName,
		region:        region,
	}
}

func (h *UploadHandler) GeneratePresignedURL(c *gin.Context) {
	var req PresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	allowedTypes := map[string]bool{
		"image/jpeg": true,
		"image/jpg":  true,
		"image/png":  true,
		"image/webp": true,
	}

	if !allowedTypes[req.ContentType] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported file content type"})
		return
	}

	extension := strings.ToLower(filepath.Ext(req.FileName))
	safeName := fmt.Sprintf("%d%s", time.Now().UnixNano(), extension)
	folder := strings.Trim(req.FolderPath, "/")
	objectKey := fmt.Sprintf("%s/%s", folder, safeName)

	//create presigned URL
	expires := 10 * time.Minute
	presignedReq, err := h.presignClient.PresignPutObject(c.Request.Context(), &s3.PutObjectInput{
		Bucket: aws.String(h.bucketName),
		Key:    aws.String(objectKey),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expires
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"failed to generate presigned URL": err.Error()})
		return
	}

	fmt.Println("URL:", presignedReq.URL)

	fileURL := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", h.bucketName, h.region, objectKey)
	presignedResponse := PresignResponse{
		PresignedURL:  presignedReq.URL,
		ObjectKey:     objectKey,
		FileAccessURL: fileURL,
		ExpiresInSec:  int(expires.Seconds()),
	}

	c.JSON(http.StatusOK, presignedResponse)
}
