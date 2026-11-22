package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"manga_app/app_config"
	"manga_app/validator_util"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type TestSuite struct {
	name           string
	mockBehavior   func(mock sqlmock.Sqlmock)
	requestBody    any
	expectedStatus int
	expectedBody   string
	shouldGenError bool
}

type MockTokenService struct {
	ShouldError bool
	Secret      string
}

func (m *MockTokenService) GenerateToken(claims jwt.Claims) (string, error) {

	if m.ShouldError {
		return "", errors.New("forced token generation error")
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.Secret))
}

func TestNewLoginHandler(t *testing.T) {

	_, gormDB, _ := SetupMockEnvironment(t)
	tokenService := &MockTokenService{}
	handler := NewLoginHandler(gormDB, tokenService)
	if handler == nil {
		t.Errorf("NewLoginHandler returned nil")
	}
}

func TestLoginHandler_PostLogin(t *testing.T) {
	ts := []TestSuite{
		{
			name: "400 Bad Request Error Binding JSON",
			mockBehavior: func(mock sqlmock.Sqlmock) {
			},
			requestBody:    LoginRequest{},
			expectedStatus: http.StatusBadRequest,
			expectedBody:   `{"error":"Key: 'LoginRequest.Username' Error:Field validation for 'Username' failed on the 'required' tag\nKey: 'LoginRequest.Password' Error:Field validation for 'Password' failed on the 'required' tag"}`,
		},
		{
			name: "404 Not Found username not found",
			mockBehavior: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT * FROM "manga_users" WHERE username = $1 ORDER BY "manga_users"."id" LIMIT $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs("admin", 1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			requestBody: LoginRequest{
				Username: "admin",
				Password: "password",
			},
			expectedStatus: http.StatusNotFound,
			expectedBody:   `{"error":"record not found"}`,
		},
		{
			name: "500 internal server error database connection error",
			mockBehavior: func(mock sqlmock.Sqlmock) {
				expectedSQL := `SELECT * FROM "manga_users" WHERE username = $1 ORDER BY "manga_users"."id" LIMIT $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs("admin", 1).
					WillReturnError(errors.New("database connection error"))
			},
			requestBody: LoginRequest{
				Username: "admin",
				Password: "password",
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   `{"error":"database connection error"}`,
		},
		{
			name: "500 internal server error invalid password",
			mockBehavior: func(mock sqlmock.Sqlmock) {

				rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_date", "updated_date"}).
					AddRow(1, "admin", "admin@gmail.com", "$2a$10$wUDCXKxa7elu9D7Hgt1Uc.yKZC0J/NLhZFnNYp1PzTJYXJqKYMeo2", time.Now(), time.Now())

				expectedSQL := `SELECT * FROM "manga_users" WHERE username = $1 ORDER BY "manga_users"."id" LIMIT $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs("admin", 1).
					WillReturnRows(rows)
			},
			requestBody: LoginRequest{
				Username: "admin",
				Password: "password",
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   `{"error":"invalid password"}`,
		},
		{
			name: "500 internal server error could not generate token",
			mockBehavior: func(mock sqlmock.Sqlmock) {

				rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_date", "updated_date"}).
					AddRow(1, "admin", "admin@gmail.com", "$2a$10$wUDCXKxa7elu9D7Hgt1Uc.yKZC0J/NLhZFnNYp1PzTJYXJqKYMeo2", time.Now(), time.Now())

				expectedSQL := `SELECT * FROM "manga_users" WHERE username = $1 ORDER BY "manga_users"."id" LIMIT $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs("admin", 1).
					WillReturnRows(rows)
			},
			requestBody: LoginRequest{
				Username: "admin",
				Password: "P@ssw0rd123",
			},
			expectedBody:   `{"error":"Could not generate token"}`,
			expectedStatus: http.StatusInternalServerError,
			shouldGenError: true,
		},
		{
			name: "200 OK Login Success",
			mockBehavior: func(mock sqlmock.Sqlmock) {

				rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_date", "updated_date"}).
					AddRow(1, "admin", "admin@gmail.com", "$2a$10$wUDCXKxa7elu9D7Hgt1Uc.yKZC0J/NLhZFnNYp1PzTJYXJqKYMeo2", time.Now(), time.Now())

				expectedSQL := `SELECT * FROM "manga_users" WHERE username = $1 ORDER BY "manga_users"."id" LIMIT $2`
				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs("admin", 1).
					WillReturnRows(rows)
			},
			requestBody: LoginRequest{
				Username: "admin",
				Password: "P@ssw0rd123",
			},
			expectedStatus: http.StatusOK,
			expectedBody:   `{"token":"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VybmFtZSI6ImFkbWluIiwiaXNzIjoibWFuZ2FfYXBwIiwiZXhwIjoxNzkzNTI0NDI3LCJpYXQiOjE3OTM1MTcyMzF9.1EN7_r0BHrvqy22wrLZYdIfcAThiRLaio4cd3zPlXIE"}`,
			shouldGenError: false,
		},
	}

	for _, tc := range ts {
		t.Run(tc.name, func(t *testing.T) {
			cfg, gormDB, sqlMock := SetupMockEnvironment(t)
			// เรียกใช้ mockBehavior ของแต่ละ case
			tc.mockBehavior(sqlMock)

			tokenService := &MockTokenService{ShouldError: tc.shouldGenError, Secret: cfg.JWTSecret}
			handler := &LoginHandler{DB: gormDB, TokenService: tokenService}

			// ตั้งค่า Gin Router
			gin.SetMode(gin.TestMode)
			r := gin.New()
			r.POST("/login", handler.PostLogin)

			// 2. Act: จำลอง HTTP Request
			jsonBody, _ := json.Marshal(tc.requestBody)

			req, _ := http.NewRequest("POST", "/login", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			if tc.name == "200 OK Login Success" {
				if w.Code != tc.expectedStatus {
					t.Errorf("Expected status %d, got %d", tc.expectedStatus, w.Code)
				}
			} else {
				if w.Code != tc.expectedStatus {
					t.Errorf("Expected status %d, got %d", tc.expectedStatus, w.Code)
				}

				if w.Body.String() != tc.expectedBody {
					t.Errorf("Expected body %s, got %s", tc.expectedBody, w.Body.String())
				}
			}

		})
	}
}

func TestPostSignup(t *testing.T) {
	ts := []TestSuite{
		{
			name: "400 Bad Request error register",
			mockBehavior: func(mock sqlmock.Sqlmock) {

			},
			requestBody: SignupRequest{
				Username:        "admin",
				Password:        "P@ssw0rd123",
				ConfirmPassword: "P@ssw0rd123",
			},
			expectedStatus: http.StatusBadRequest,
			expectedBody:   `{"error register":"Key: 'SignupRequest.Email' Error:Field validation for 'Email' failed on the 'required' tag"}`,
			shouldGenError: false,
		},
		{
			name: "500 Internal server error password length exceeds",
			mockBehavior: func(mock sqlmock.Sqlmock) {

			},
			requestBody: SignupRequest{
				Username:        "admin",
				Password:        string(bytes.Repeat([]byte("P@ssw0rd123"), 73)),
				ConfirmPassword: string(bytes.Repeat([]byte("P@ssw0rd123"), 73)),
				Email:           "admin@gmail.com",
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   `{"error":"bcrypt: password length exceeds 72 bytes"}`,
			shouldGenError: false,
		},
		{
			name: "500 Internal server error failed to create user",
			mockBehavior: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				expectedSQL := `INSERT INTO "manga_users"`

				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(
						"admin1",
						"admin@gmail.com",
						sqlmock.AnyArg(),
						sqlmock.AnyArg(),
						sqlmock.AnyArg()).
					WillReturnError(errors.New("Failed to create record"))

				mock.ExpectRollback()
			},
			requestBody: SignupRequest{
				Username:        "admin1",
				Password:        "P@ssw0rd123",
				ConfirmPassword: "P@ssw0rd123",
				Email:           "admin@gmail.com",
			},
			expectedStatus: http.StatusInternalServerError,
			expectedBody:   `{"error":"failed to create user"}`,
			shouldGenError: false,
		},
		{
			name: "200 Ok Success",
			mockBehavior: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				expectedSQL := `INSERT INTO "manga_users"`

				mock.ExpectQuery(regexp.QuoteMeta(expectedSQL)).
					WithArgs(
						"admin1",
						"admin@gmail.com",
						sqlmock.AnyArg(),
						sqlmock.AnyArg(),
						sqlmock.AnyArg()).
					WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
				mock.ExpectCommit()
			},
			requestBody: SignupRequest{
				Username:        "admin1",
				Password:        "P@ssw0rd123",
				ConfirmPassword: "P@ssw0rd123",
				Email:           "admin@gmail.com",
			},
			expectedStatus: http.StatusOK,
			expectedBody:   `{"error":"failed to create user"}`,
			shouldGenError: false,
		},
	}

	for _, tc := range ts {
		t.Run(tc.name, func(t *testing.T) {
			cfg, gormDB, sqlMock := SetupMockEnvironment(t)

			// เรียกใช้ mockBehavior ของแต่ละ case
			tc.mockBehavior(sqlMock)

			tokenService := &MockTokenService{ShouldError: tc.shouldGenError, Secret: cfg.JWTSecret}
			handler := &LoginHandler{DB: gormDB, TokenService: tokenService}

			// ตั้งค่า Gin Router
			gin.SetMode(gin.TestMode)
			r := gin.New()
			// registration custom validation
			if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
				if err := SetUpCustomValidators(t, v); err != nil {
					log.Fatalf("failed to set up custom validators %v", err)
				}
			}

			r.POST("/signup", handler.PostSignup)

			// 2. Act: จำลอง HTTP Request
			jsonBody, _ := json.Marshal(tc.requestBody)

			req, _ := http.NewRequest("POST", "/signup", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			if tc.name == "200 Ok Success" {
				if w.Code != tc.expectedStatus {
					t.Errorf("Expected status %d, got %d", tc.expectedStatus, w.Code)
				}
			} else {
				if w.Code != tc.expectedStatus {
					t.Errorf("Expected status %d, got %d", tc.expectedStatus, w.Code)
				}

				if w.Body.String() != tc.expectedBody {
					t.Errorf("Expected body %s, got %s", tc.expectedBody, w.Body.String())
				}
			}

		})
	}

}

func SetupMockEnvironment(t *testing.T) (*app_config.Config, *gorm.DB, sqlmock.Sqlmock) {

	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("an error '%s' was not expected when opening a stub database connection", err)
	}

	// เชื่อม GORM เข้ากับ Mock Database
	gormDB, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("an error '%s' was not expected when opening a stub database connection", err)
	}

	// load config
	envContent := `DB_HOST=localhost
DB_PORT=5432
DB_USER=root
DB_PASSWORD=secret
DB_NAME=testdb
DB_SEARCH_PATH=public
PORT=8080`
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	err = os.WriteFile(envPath, []byte(envContent), 0644)
	if err != nil {

		t.Fatalf("failed to create temp env file: %v", err)
	}

	// ย้าย Working Directory ชั่วคราวไปที่ Directory ที่มีไฟล์ .env
	originalWd, _ := os.Getwd()
	os.Chdir(tmpDir)
	defer os.Chdir(originalWd)

	cfg, err := app_config.LoadConfig()

	if err != nil {
		t.Fatalf("expected no error , got %v", err)
	}

	if cfg == nil {
		t.Fatal("expected cfg not to be nil")
	}

	return cfg, gormDB, mock
}

func SetUpCustomValidators(t *testing.T, v *validator.Validate) error {
	t.Helper()
	_ = v.RegisterValidation("is_valid_email", validator_util.IsValidEmail)
	_ = v.RegisterValidation("len_password", validator_util.LenPassword)
	_ = v.RegisterValidation("has_upper", validator_util.HasUpper)
	_ = v.RegisterValidation("has_lower", validator_util.HasLower)
	_ = v.RegisterValidation("has_number", validator_util.HasNumber)
	_ = v.RegisterValidation("has_special", validator_util.HasSpacial)

	return nil
}
