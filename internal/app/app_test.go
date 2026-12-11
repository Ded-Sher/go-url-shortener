package app_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shortener/internal/app"
)

const (
	baseURL      = "http://localhost:8080"
	testKey      = "shortener-test-signing-key"
	userURLsPath = "/api/user/urls"
)

type userLink struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func TestShortenRedirectAndList(t *testing.T) {
	handler := app.New(baseURL, []byte(testKey))
	const firstURL = "https://example.com/first?q=go#section"
	const secondURL = "http://example.org/second"

	firstShort, cookie := shorten(t, handler, firstURL, nil)
	if cookie == nil || cookie.Name != "user_id" || cookie.Path != "/" || !cookie.HttpOnly {
		t.Fatalf("user cookie has unexpected attributes: %+v", cookie)
	}
	userID, _, ok := strings.Cut(cookie.Value, ":")
	if !ok || userID == "" || cookie.Value != signedCookie(userID).Value {
		t.Fatal("expected a nonempty user ID and a valid HMAC-SHA256 signature")
	}

	secondShort, replacement := shorten(t, handler, secondURL, cookie)
	if replacement != nil || secondShort == firstShort {
		t.Fatal("expected a distinct link and reusable user cookie")
	}

	response := send(handler, http.MethodGet, firstShort, "", nil)
	checkStatus(t, response, http.StatusTemporaryRedirect)
	if got := response.Header().Get("Location"); got != firstURL {
		t.Fatalf("Location = %q, want %q", got, firstURL)
	}
	checkStatus(t, send(handler, http.MethodGet, "/unknown", "", nil), http.StatusNotFound)

	response = send(handler, http.MethodGet, userURLsPath, "", cookie)
	checkStatus(t, response, http.StatusOK)
	links := decodeJSON[[]userLink](t, response)
	want := []userLink{
		{ShortURL: firstShort, OriginalURL: firstURL},
		{ShortURL: secondShort, OriginalURL: secondURL},
	}
	if len(links) != len(want) || links[0] != want[0] || links[1] != want[1] {
		t.Fatalf("links = %+v, want %+v", links, want)
	}

	const otherURL = "https://example.net/private"
	otherShort, otherCookie := shorten(t, handler, otherURL, nil)
	if otherCookie == nil || otherCookie.Value == cookie.Value {
		t.Fatal("expected a new identity for the second user")
	}
	response = send(handler, http.MethodGet, userURLsPath, "", otherCookie)
	checkStatus(t, response, http.StatusOK)
	links = decodeJSON[[]userLink](t, response)
	if len(links) != 1 || links[0] != (userLink{ShortURL: otherShort, OriginalURL: otherURL}) {
		t.Fatalf("expected only the second user's link, got %+v", links)
	}
}

func TestUserURLsCookieCases(t *testing.T) {
	handler := app.New(baseURL, []byte(testKey))
	owner := signedCookie("owner")
	shorten(t, handler, "https://example.com/private", owner)
	forged := signedCookie("another-user")
	_, signature, _ := strings.Cut(forged.Value, ":")
	forged.Value = "owner:" + signature

	tests := []struct {
		name        string
		cookie      *http.Cookie
		status      int
		replacement bool
	}{
		{name: "missing", status: http.StatusNoContent, replacement: true},
		{name: "valid with no links", cookie: signedCookie("empty-user"), status: http.StatusNoContent},
		{name: "empty cookie", cookie: &http.Cookie{Name: "user_id"}, status: http.StatusUnauthorized},
		{name: "missing ID", cookie: &http.Cookie{Name: "user_id", Value: ":" + signature}, status: http.StatusUnauthorized},
		{name: "malformed", cookie: &http.Cookie{Name: "user_id", Value: "owner"}, status: http.StatusUnauthorized},
		{name: "tampered ID", cookie: forged, status: http.StatusNoContent, replacement: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(handler, http.MethodGet, userURLsPath, "", tt.cookie)
			checkStatus(t, response, tt.status)
			if tt.status == http.StatusNoContent && response.Body.Len() != 0 {
				t.Fatalf("expected empty body, got %q", response.Body.String())
			}
			cookies := response.Result().Cookies()
			if gotReplacement := len(cookies) == 1; gotReplacement != tt.replacement || len(cookies) > 1 {
				t.Fatalf("got %d cookies, expected replacement = %v", len(cookies), tt.replacement)
			}
			if tt.replacement && tt.cookie != nil && cookies[0].Value == tt.cookie.Value {
				t.Fatal("the invalid cookie was not replaced")
			}
		})
	}
}

func TestShortenReplacesInvalidCookie(t *testing.T) {
	handler := app.New(baseURL, []byte(testKey))
	for _, value := range []string{"", "some-user:wrong-signature"} {
		untrusted := &http.Cookie{Name: "user_id", Value: value}
		_, replacement := shorten(t, handler, "https://example.com", untrusted)
		if replacement == nil || replacement.Value == value {
			t.Fatal("expected a new cookie for an invalid identity")
		}
		response := send(handler, http.MethodGet, userURLsPath, "", replacement)
		checkStatus(t, response, http.StatusOK)
		if got := decodeJSON[[]userLink](t, response); len(got) != 1 {
			t.Fatalf("expected one link for the new user, got %+v", got)
		}
	}
}

func TestShortenRejectsInvalidInput(t *testing.T) {
	handler := app.New(baseURL, []byte(testKey))
	for _, body := range []string{
		`{}`,
		`{"url":42}`,
		`{"url":`,
		`{"url":"https://example.com"} {}`,
		`{"url":"/relative"}`,
		`{"url":"ftp://example.com"}`,
	} {
		t.Run(body, func(t *testing.T) {
			response := send(handler, http.MethodPost, "/api/shorten", body, nil)
			checkStatus(t, response, http.StatusBadRequest)
			if response.Header().Get("Set-Cookie") != "" {
				t.Fatal("invalid request must not issue a cookie")
			}
		})
	}
}

func shorten(t *testing.T, handler http.Handler, originalURL string, cookie *http.Cookie) (string, *http.Cookie) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": originalURL})
	if err != nil {
		t.Fatal(err)
	}
	response := send(handler, http.MethodPost, "/api/shorten", string(body), cookie)
	checkStatus(t, response, http.StatusOK)
	link := decodeJSON[struct {
		Result string `json:"result"`
	}](t, response).Result
	if !strings.HasPrefix(link, baseURL+"/") || link == baseURL+"/" {
		t.Fatalf("result does not contain a short URL: %q", link)
	}
	cookies := response.Result().Cookies()
	if len(cookies) == 0 {
		return link, nil
	}
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want at most one", len(cookies))
	}
	return link, cookies[0]
}

func send(handler http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func checkStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status = %d, want %d, body = %q", response.Code, want, response.Body.String())
	}
}

func decodeJSON[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func signedCookie(userID string) *http.Cookie {
	mac := hmac.New(sha256.New, []byte(testKey))
	mac.Write([]byte(userID))
	return &http.Cookie{Name: "user_id", Value: userID + ":" + hex.EncodeToString(mac.Sum(nil))}
}
