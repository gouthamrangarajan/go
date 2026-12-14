package services

import (
	"datastar-grocery/components"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/securecookie"
)

type AuthorizationService struct {
	sessionDuration time.Duration
	cookieName      string
	isDevelopment   bool
	userId          string
	cookieHashKey   string
	cookieBlockKey  string
}

func NewAuthorizationService() *AuthorizationService {
	return &AuthorizationService{
		sessionDuration: 365 * 24 * time.Hour,
		cookieName:      "grocery",
		isDevelopment:   os.Getenv("ENV") == "Development",
		userId:          os.Getenv("USER_ID"),
		cookieHashKey:   os.Getenv("COOKIE_HASH_KEY"),
		cookieBlockKey:  os.Getenv("COOKIE_BLOCK_KEY"),
	}
}

func (a *AuthorizationService) GenerateUserIdCookie() (http.Cookie, error) {
	secure := true
	if a.isDevelopment {
		secure = false
	}

	value := map[string]interface{}{
		"user_id": a.userId,
		"created": time.Now().Unix(),
	}

	hashKey, err := base64.StdEncoding.DecodeString(a.cookieHashKey)
	if err != nil {
		fmt.Printf("Error decoding COOKIE_HASH_KEY: %v\n", err)
		return http.Cookie{}, err
	}
	blockKey, err := base64.StdEncoding.DecodeString(a.cookieBlockKey)
	if err != nil {
		fmt.Printf("Error decoding COOKIE_BLOCK_KEY: %v\n", err)
		return http.Cookie{}, err
	}

	newSecureCookie := securecookie.New(hashKey, blockKey)
	cookieValue, err := newSecureCookie.Encode(a.cookieName, value)
	if err != nil {
		fmt.Printf("Error encoding cookie: %v\n", err)
		return http.Cookie{}, err
	}

	cookie := http.Cookie{
		Name:     a.cookieName,
		Value:    cookieValue,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		MaxAge:   int(a.sessionDuration.Seconds()),
		SameSite: http.SameSiteLaxMode,
	}
	return cookie, nil
}
func (a *AuthorizationService) validateUserIdInCookie(request *http.Request) bool {
	hashKey, err := base64.StdEncoding.DecodeString(a.cookieHashKey)
	if err != nil {
		fmt.Printf("Error decoding COOKIE_HASH_KEY: %v\n", err)
		return false
	}
	blockKey, err := base64.StdEncoding.DecodeString(a.cookieBlockKey)
	if err != nil {
		fmt.Printf("Error decoding COOKIE_BLOCK_KEY: %v\n", err)
		return false
	}

	newSecureCookie := securecookie.New(hashKey, blockKey)

	if cookie, err := request.Cookie(a.cookieName); err == nil {
		value := make(map[string]interface{})
		// This  checks for tampering and expiration automatically
		if err = newSecureCookie.Decode(a.cookieName, cookie.Value, &value); err == nil {
			if value["user_id"] == os.Getenv("USER_ID") &&
				time.Now().Unix()-value["created"].(int64) < int64(a.sessionDuration.Seconds()) {
				return true
			}
		}
	}
	return false
}

func (a *AuthorizationService) ChiMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, "/assets") || request.URL.Path == "/login" {
			next.ServeHTTP(responseWriter, request)
			return
		}
		if a.validateUserIdInCookie(request) {
			next.ServeHTTP(responseWriter, request)
			return
		}

		if request.Method == "GET" && request.URL.Path == "/" {
			sort := request.URL.Query().Get("sort")
			suggestions := request.URL.Query().Get("suggestions")
			// fmt.Printf("%v\n", base64.StdEncoding.EncodeToString(securecookie.GenerateRandomKey(32)))
			// fmt.Printf("%v\n", base64.StdEncoding.EncodeToString(securecookie.GenerateRandomKey(32)))
			// fmt.Printf("%v\n", base64.StdEncoding.EncodeToString(securecookie.GenerateRandomKey(32)))
			// fmt.Printf("%v\n", base64.StdEncoding.EncodeToString(securecookie.GenerateRandomKey(32)))
			components.MainElForLogin(sort, suggestions).Render(request.Context(), responseWriter)
			return

		}
		http.Error(responseWriter, "Unauthorized", http.StatusUnauthorized)
	})
}
