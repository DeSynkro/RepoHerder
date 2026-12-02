package web_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestStaticCSSIsServed(t *testing.T) {
	env := newTestEnv(t)
	response, err := env.client.Get(env.server.URL + "/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /static/app.css = %d, want 200", response.StatusCode)
	}
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/css") {
		t.Fatalf("Content-Type = %q, want text/css", contentType)
	}
}
