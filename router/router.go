package router

import (
	"log"
	"manga_app/app_config"
	"manga_app/handlers"
	"manga_app/middleware"
	"manga_app/services"
	"manga_app/validator_util"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func SetupRouter(db *gorm.DB, cfg *app_config.Config, s3Client *s3.Client, snsClient *sns.Client) *gin.Engine {
	// ใช้ gin.New() แทน gin.Default() เพื่อปิด Built-in Logger ของ Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Attach Custom JSON Logger และ Recovery Middleware
	r.Use(middleware.StructuredLogger())
	r.Use(gin.Recovery())

	// registration custom validation
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {

		if err := SetUpCustomValidators(v); err != nil {
			log.Fatalf("failed to set up custom validators %v", err)
		}
	}

	// initialize Service
	jwtService := &services.JWTService{
		Secret: cfg.JWTSecret,
	}

	// initialize Handler
	mangaLoginHandler := handlers.NewLoginHandler(db, jwtService)
	mangaSystemParameterHandler := handlers.NewMangaSystemParameterHandler(db)
	uploadHandler := handlers.NewUploadHandler(s3Client, cfg.AWSBucketName, cfg.AWSRegion)
	mangaBookHandler := handlers.NewMangaBookHandler(db, s3Client, cfg.AWSBucketName)
	mangaOrderHandler := handlers.NewMangaOrderHandler(db, snsClient, cfg.SNSTopicARN)

	// Health Check Endpoint
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "UP"})
	})

	apiV1 := r.Group("/api/v1")
	{

		apiV1.POST("/login", mangaLoginHandler.PostLogin)
		apiV1.POST("/signup", mangaLoginHandler.PostSignup)
		// Parameter Group
		params := apiV1.Group("/parameter")
		params.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		{
			params.GET("", mangaSystemParameterHandler.GetMangaSystemParameters)
			params.GET("/:id", mangaSystemParameterHandler.GetMangaSystemParameterById)
			params.POST("", mangaSystemParameterHandler.CreateMangaSystemParameter)
			params.PUT("", mangaSystemParameterHandler.PutMangaSystemParameter)
			params.PATCH("/:id", mangaSystemParameterHandler.PatchMangaSystemParameter)
			params.DELETE("/:id", mangaSystemParameterHandler.DeleteMangaSystemParameterById)

		}

		upload := apiV1.Group("/upload")
		//upload.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		{
			upload.POST("/presigned-url", uploadHandler.GeneratePresignedURL)
		}

		book := apiV1.Group("/book")
		{
			book.POST("", mangaBookHandler.CreateMangaBookHandler)
			book.GET("", mangaBookHandler.GetMangaBookHandler)
			book.GET("/:id", mangaBookHandler.GetMangaBooksByIdHandler)
			book.PUT("", mangaBookHandler.PutMangaBooksHandler)
			book.PATCH("/:id", mangaBookHandler.PatchMangaBooksHandler)
			book.DELETE("/:id", mangaBookHandler.DeleteMangaBookByIdHandler)
		}

		order := apiV1.Group("/order")
		{
			order.POST("", mangaOrderHandler.CreateMangaOrderHandler)
		}
	}
	return r
}

func SetUpCustomValidators(v *validator.Validate) error {

	_ = v.RegisterValidation("is_valid_email", validator_util.IsValidEmail)
	_ = v.RegisterValidation("len_password", validator_util.LenPassword)
	_ = v.RegisterValidation("has_upper", validator_util.HasUpper)
	_ = v.RegisterValidation("has_lower", validator_util.HasLower)
	_ = v.RegisterValidation("has_number", validator_util.HasNumber)
	_ = v.RegisterValidation("has_special", validator_util.HasSpacial)

	return nil
}
