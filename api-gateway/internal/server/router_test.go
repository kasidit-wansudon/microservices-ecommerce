package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"

	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/config"
)

const testSecret = "test-secret"

func init() { gin.SetMode(gin.TestMode) }

// startGateway runs a real gateway in front of one backend that echoes who it
// thinks is calling, and behaves like the real services: no trailing slashes.
func startGateway(t *testing.T, rdb *redis.Client) (string, *http.Client) {
	t.Helper()
	backend := gin.New()
	echo := func(c *gin.Context) {
		if _, err := io.Copy(io.Discard, c.Request.Body); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Header("Access-Control-Allow-Origin", "*")
		c.JSON(http.StatusOK, gin.H{
			"path": c.Request.URL.Path,
			"user": c.GetHeader("X-User-ID"),
			"role": c.GetHeader("X-User-Role"),
		})
	}
	for _, r := range []string{"products", "categories", "orders", "users", "auth", "payments"} {
		backend.Any("/api/v1/"+r, echo)
		backend.Any("/api/v1/"+r+"/:id", echo)
	}
	backend.POST("/api/v1/webhooks/stripe", echo)
	backendSrv := httptest.NewServer(backend)
	t.Cleanup(backendSrv.Close)

	router, err := NewRouter(&config.Config{
		JWTSecret:         testSecret,
		ProductServiceURL: backendSrv.URL,
		OrderServiceURL:   backendSrv.URL,
		PaymentServiceURL: backendSrv.URL,
		UserServiceURL:    backendSrv.URL,
	}, rdb)
	if err != nil {
		t.Fatal(err)
	}
	gw := httptest.NewServer(router)
	t.Cleanup(gw.Close)
	return gw.URL, gw.Client()
}

func sign(t *testing.T, claims jwt.MapClaims, method jwt.SigningMethod, key any) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func do(t *testing.T, client *http.Client, method, url string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func TestCollectionRoutesReachTheBackendWithoutRedirect(t *testing.T) {
	base, client := startGateway(t, nil)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	for _, path := range []string{"/api/v1/products", "/api/v1/products/42", "/api/v1/categories"} {
		resp, body := do(t, client, http.MethodGet, base+path, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"path":"`+path+`"`) {
			t.Errorf("GET %s = %d %s", path, resp.StatusCode, body)
		}
	}
}

func TestAuthentication(t *testing.T) {
	base, client := startGateway(t, nil)
	valid := jwt.MapClaims{"sub": "u1", "role": "user", "exp": time.Now().Add(time.Minute).Unix()}
	expired := jwt.MapClaims{"sub": "u1", "exp": time.Now().Add(-time.Minute).Unix()}
	eternal := jwt.MapClaims{"sub": "u1"}

	cases := []struct {
		name, method, path, token string
		want                      int
	}{
		{"private without token", "GET", "/api/v1/orders", "", 401},
		{"private with token", "GET", "/api/v1/orders", sign(t, valid, jwt.SigningMethodHS256, []byte(testSecret)), 200},
		{"wrong secret", "GET", "/api/v1/orders", sign(t, valid, jwt.SigningMethodHS256, []byte("other")), 401},
		{"unsigned token", "GET", "/api/v1/orders", sign(t, valid, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType), 401},
		{"expired token", "GET", "/api/v1/orders", sign(t, expired, jwt.SigningMethodHS256, []byte(testSecret)), 401},
		{"token without expiry", "GET", "/api/v1/orders", sign(t, eternal, jwt.SigningMethodHS256, []byte(testSecret)), 401},
		{"writing products is private", "POST", "/api/v1/products", "", 401},
		{"login is public", "POST", "/api/v1/auth/login", "", 200},
		{"stripe webhook is public", "POST", "/api/v1/webhooks/stripe", "", 200},
		{"prefix lookalike is not public", "GET", "/api/v1/productsx", "", 401},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := map[string]string{}
			if tc.token != "" {
				h["Authorization"] = "Bearer " + tc.token
			}
			if resp, body := do(t, client, tc.method, base+tc.path, h); resp.StatusCode != tc.want {
				t.Errorf("got %d want %d: %s", resp.StatusCode, tc.want, body)
			}
		})
	}
}

func TestIdentityHeadersCannotBeForged(t *testing.T) {
	base, client := startGateway(t, nil)
	forged := map[string]string{"X-User-ID": "admin", "X-User-Role": "admin"}

	if _, body := do(t, client, "GET", base+"/api/v1/products", forged); strings.Contains(body, "admin") {
		t.Errorf("forged identity reached the backend on a public route: %s", body)
	}

	forged["Authorization"] = "Bearer " + sign(t, jwt.MapClaims{
		"sub": "u1", "role": "user", "exp": time.Now().Add(time.Minute).Unix(),
	}, jwt.SigningMethodHS256, []byte(testSecret))
	if _, body := do(t, client, "GET", base+"/api/v1/orders", forged); !strings.Contains(body, `"role":"user","user":"u1"`) {
		t.Errorf("identity not taken from the token: %s", body)
	}
}

func TestCORSHeaderIsSentOnce(t *testing.T) {
	base, client := startGateway(t, nil)
	resp, _ := do(t, client, "GET", base+"/api/v1/products", nil)
	if got := resp.Header.Values("Access-Control-Allow-Origin"); len(got) != 1 {
		t.Errorf("Access-Control-Allow-Origin sent %d times: %v", len(got), got)
	}
}

func TestRateLimitCountsEveryRequest(t *testing.T) {
	mr := miniredis.RunT(t)
	base, client := startGateway(t, redis.NewClient(&redis.Options{Addr: mr.Addr()}))

	limited := 0
	for i := 0; i < 105; i++ {
		// A client cannot escape the limit by inventing addresses or keys.
		resp, _ := do(t, client, "GET", base+"/health", map[string]string{
			"X-Forwarded-For": "10.0.0." + string(rune('0'+i%10)),
			"X-API-Key":       "key-" + string(rune('a'+i%26)),
		})
		if resp.StatusCode == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 5 {
		t.Errorf("limit is 100: 5 of 105 requests should be refused, got %d", limited)
	}
}

func TestLargeBodiesAreRefused(t *testing.T) {
	base, client := startGateway(t, nil)
	post := func(size int, announced bool) int {
		t.Helper()
		var body io.Reader = strings.NewReader(strings.Repeat("x", size))
		if !announced {
			body = io.MultiReader(body) // hides the length: sent in chunks
		}
		resp, err := client.Post(base+"/api/v1/auth/login", "application/json", body)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	for _, announced := range []bool{true, false} {
		if got := post(1<<20, announced); got != http.StatusOK {
			t.Errorf("1 MB, size announced %v: got %d", announced, got)
		}
		for i := 0; i < 6; i++ { // more often than the circuit breaker tolerates failures
			if got := post(2<<20, announced); got != http.StatusRequestEntityTooLarge {
				t.Errorf("2 MB, size announced %v: got %d", announced, got)
			}
		}
	}
}
