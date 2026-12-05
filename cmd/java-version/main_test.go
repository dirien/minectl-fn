package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-resty/resty/v2"
)

const (
	testVersion          = "1.21.4"
	testNoServerVersion  = "c0.0.11a"
	testManifestPath     = "/version_manifest.json"
	testServerPath       = "/server.jar"
	testNotFoundResponse = "server binary not found for version "
)

// newTestService returns a service that reads the manifest and the version
// details from a fake upstream. The manifest lists testVersion with a server
// download and testNoServerVersion without one.
func newTestService(t *testing.T) (*service, *httptest.Server) {
	t.Helper()

	mux := http.NewServeMux()
	upstream := httptest.NewServer(mux)
	t.Cleanup(upstream.Close)

	mux.HandleFunc(testManifestPath, func(writer http.ResponseWriter, _ *http.Request) {
		writeBody(t, writer, `{"latest":{"release":"`+testVersion+`"},"versions":[
			{"id":"`+testVersion+`","url":"`+upstream.URL+`/v/`+testVersion+`.json"},
			{"id":"`+testNoServerVersion+`","url":"`+upstream.URL+`/v/`+testNoServerVersion+`.json"}
		]}`)
	})
	mux.HandleFunc("/v/"+testVersion+".json", func(writer http.ResponseWriter, _ *http.Request) {
		writeBody(t, writer, `{"id":"`+testVersion+`","downloads":{"server":{"url":"`+upstream.URL+testServerPath+`"}}}`)
	})
	mux.HandleFunc("/v/"+testNoServerVersion+".json", func(writer http.ResponseWriter, _ *http.Request) {
		writeBody(t, writer, `{"id":"`+testNoServerVersion+`","downloads":{}}`)
	})

	return &service{
		client:      resty.New(),
		manifestURL: upstream.URL + testManifestPath,
	}, upstream
}

func get(t *testing.T, svc *service, path string) (int, string) {
	t.Helper()

	rec := httptest.NewRecorder()
	svc.router().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))

	return rec.Code, rec.Body.String()
}

func writeBody(t *testing.T, writer http.ResponseWriter, body string) {
	t.Helper()

	_, err := io.WriteString(writer, body)
	if err != nil {
		t.Error(err)
	}
}

func TestBinaryReturnsDownloadURL(t *testing.T) {
	t.Parallel()

	svc, upstream := newTestService(t)

	code, body := get(t, svc, "/binary/"+testVersion)

	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusOK, body)
	}

	want := upstream.URL + testServerPath
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestBinaryUnknownVersionReturnsNotFound(t *testing.T) {
	t.Parallel()

	svc, _ := newTestService(t)

	code, body := get(t, svc, "/binary/0.0.1")

	if code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusNotFound, body)
	}

	if !strings.Contains(body, testNotFoundResponse+"0.0.1") {
		t.Errorf("body = %q, want it to contain %q", body, testNotFoundResponse+"0.0.1")
	}
}

func TestBinaryVersionWithoutServerDownloadReturnsNotFound(t *testing.T) {
	t.Parallel()

	svc, _ := newTestService(t)

	code, body := get(t, svc, "/binary/"+testNoServerVersion)

	if code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusNotFound, body)
	}

	if !strings.Contains(body, testNotFoundResponse+testNoServerVersion) {
		t.Errorf("body = %q, want it to contain %q", body, testNotFoundResponse+testNoServerVersion)
	}
}
