package middleware

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Group-project-bridgeon/purchasing/internal/security"
	"github.com/Group-project-bridgeon/purchasing/internal/testfixture"
	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

func TestStandardizedAuthResponses(t *testing.T) {
	s := testfixture.NewSigner(t)
	verifier, err := security.Load(s.PublicPath, "erp-auth", "erp-api")
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Use(HumanIdentity(verifier))
	app.Get("/test", func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	validToken := s.Token(t, []string{"purchasing.purchase-orders:read"}, nil)
	expiredToken := s.Token(t, nil, func(c jwt.MapClaims) {
		c["iat"] = time.Now().Unix() - 600
		c["nbf"] = c["iat"]
		c["exp"] = time.Now().Unix() - 1
	})

	tests := []struct {
		name          string
		authHeader    string
		setAuthHeader bool
		expectedCode  int
		expectedWWW   string
		expectedError string
	}{
		{
			name:          "missing authorization header",
			setAuthHeader: false,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "authorization header is required",
		},
		{
			name:          "empty authorization header",
			authHeader:    "",
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "authorization header is required",
		},
		{
			name:          "non-bearer scheme",
			authHeader:    "Basic dXNlcjpwYXNz",
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "authorization header must be in Bearer {token} format",
		},
		{
			name:          "bearer without token",
			authHeader:    "Bearer",
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "authorization header must be in Bearer {token} format",
		},
		{
			name:          "bearer with extra fields",
			authHeader:    "Bearer token extra",
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "authorization header must be in Bearer {token} format",
		},
		{
			name:          "expired token",
			authHeader:    "Bearer " + expiredToken,
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "token has expired",
		},
		{
			name:          "invalid token",
			authHeader:    "Bearer invalid.token.payload",
			setAuthHeader: true,
			expectedCode:  fiber.StatusUnauthorized,
			expectedWWW:   "Bearer",
			expectedError: "invalid or malformed token",
		},
		{
			name:          "valid token",
			authHeader:    "Bearer " + validToken,
			setAuthHeader: true,
			expectedCode:  fiber.StatusOK,
			expectedWWW:   "",
			expectedError: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/test", nil)
			if tc.setAuthHeader {
				req.Header.Set("Authorization", tc.authHeader)
			}

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.expectedCode {
				t.Errorf("status code = %d; want %d", resp.StatusCode, tc.expectedCode)
			}

			if tc.expectedWWW != "" {
				if got := resp.Header.Get("WWW-Authenticate"); got != tc.expectedWWW {
					t.Errorf("WWW-Authenticate = %q; want %q", got, tc.expectedWWW)
				}
			}

			if tc.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				var bodyMap map[string]string
				if err := json.Unmarshal(body, &bodyMap); err != nil {
					t.Fatalf("failed to decode response JSON: %v", err)
				}
				if bodyMap["error"] != tc.expectedError {
					t.Errorf("error = %q; want %q", bodyMap["error"], tc.expectedError)
				}
			}
		})
	}
}
