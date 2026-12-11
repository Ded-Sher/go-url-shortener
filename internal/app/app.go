package app

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

const maxRequestBody = 1 << 20

type application struct {
	baseURL string
	cookies auth.Cookies
	store   *storage.Memory
}

type shortenRequest struct {
	URL string `json:"url"`
}

type shortenResponse struct {
	Result string `json:"result"`
}

type userURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func New(baseURL string, signingKey []byte) http.Handler {
	app := &application{
		baseURL: strings.TrimRight(baseURL, "/"),
		cookies: auth.NewCookies(signingKey),
		store:   storage.NewMemory(),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", app.shorten)
	mux.HandleFunc("GET /{id}", app.redirect)
	mux.HandleFunc("GET /api/user/urls", app.userURLs)
	return mux
}

func (a *application) shorten(w http.ResponseWriter, r *http.Request) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	var request shortenRequest
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "expected a JSON object with a url field", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		http.Error(w, "expected a single JSON object", http.StatusBadRequest)
		return
	}
	target, err := url.Parse(request.URL)
	if err != nil || target.Hostname() == "" || (target.Scheme != "http" && target.Scheme != "https") {
		http.Error(w, "url must be an absolute HTTP or HTTPS URL", http.StatusBadRequest)
		return
	}

	userID, err := a.cookies.Read(r)
	if err != nil {
		userID, err = a.cookies.Issue(w)
		if err != nil {
			serverError(w, err)
			return
		}
	}

	id := a.store.Save(userID, request.URL)
	writeJSON(w, shortenResponse{Result: a.shortURL(id)})
}

func (a *application) redirect(w http.ResponseWriter, r *http.Request) {
	originalURL, ok := a.store.Find(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

func (a *application) userURLs(w http.ResponseWriter, r *http.Request) {
	userID, err := a.cookies.Read(r)
	if errors.Is(err, auth.ErrMalformedCookie) {
		http.Error(w, "invalid user cookie format", http.StatusUnauthorized)
		return
	}
	if err != nil {
		if _, err := a.cookies.Issue(w); err != nil {
			serverError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	links := a.store.List(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]userURL, 0, len(links))
	for _, link := range links {
		response = append(response, userURL{
			ShortURL:    a.shortURL(link.ID),
			OriginalURL: link.OriginalURL,
		})
	}
	writeJSON(w, response)
}

func (a *application) shortURL(id string) string {
	return a.baseURL + "/" + id
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
