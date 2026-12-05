package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// useUpstream points the service at a fake upstream for one test.
func useUpstream(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)

	oldFormat, oldLinks, oldClient := downloadURLFormat, downloadLinksURL, httpClient
	t.Cleanup(func() {
		downloadURLFormat, downloadLinksURL, httpClient = oldFormat, oldLinks, oldClient
	})
	downloadURLFormat = upstream.URL + "/bin-linux/bedrock-server-%s.zip"
	downloadLinksURL = upstream.URL + "/api/v1.0/download/links"
	httpClient = upstream.Client()
	return upstream
}

func get(t *testing.T, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	newRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Code, string(body)
}

func TestBinaryReturnsDownloadURL(t *testing.T) {
	var gotMethod, gotPath, gotUserAgent string
	upstream := useUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotUserAgent = r.Method, r.URL.Path, r.UserAgent()
		w.WriteHeader(http.StatusOK)
	})

	code, body := get(t, "/binary/1.26.66.1")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusOK, body)
	}
	want := upstream.URL + "/bin-linux/bedrock-server-1.26.66.1.zip"
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
	if gotMethod != http.MethodHead {
		t.Errorf("upstream method = %q, want HEAD", gotMethod)
	}
	if gotPath != "/bin-linux/bedrock-server-1.26.66.1.zip" {
		t.Errorf("upstream path = %q", gotPath)
	}
	if gotUserAgent != "Mozilla/5.0" {
		t.Errorf("upstream User-Agent = %q, want Mozilla/5.0", gotUserAgent)
	}
}

func TestDefaultDownloadURLUsesMinecraftNet(t *testing.T) {
	want := "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-%s.zip"
	if downloadURLFormat != want {
		t.Errorf("downloadURLFormat = %q, want %q", downloadURLFormat, want)
	}
}

func TestBinaryUpstreamErrorStatusReturnsNotFound(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			useUpstream(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			})

			code, body := get(t, "/binary/0.0.0")

			if code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d (body %q)", code, http.StatusNotFound, body)
			}
		})
	}
}

func TestBinaryUnreachableUpstreamReturnsBadGateway(t *testing.T) {
	upstream := useUpstream(t, func(w http.ResponseWriter, r *http.Request) {})
	upstream.Close()

	code, body := get(t, "/binary/1.26.66.1")

	if code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
	}
}

func TestLatestReturnsBedrockLinuxURL(t *testing.T) {
	const want = "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-1.26.66.1.zip"
	var gotUserAgent string
	useUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.UserAgent()
		_, _ = io.WriteString(w, `{"result":{"links":[
			{"downloadType":"serverBedrockWindows","downloadUrl":"https://example.com/win.zip"},
			{"downloadType":"serverBedrockLinux","downloadUrl":"`+want+`"},
			{"downloadType":"serverJar","downloadUrl":"https://example.com/server.jar"}
		]}}`)
	})

	code, body := get(t, "/latest")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusOK, body)
	}
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
	if gotUserAgent != "Mozilla/5.0" {
		t.Errorf("upstream User-Agent = %q, want Mozilla/5.0", gotUserAgent)
	}
}

func TestLatestUpstreamFailureReturnsBadGateway(t *testing.T) {
	tests := map[string]http.HandlerFunc{
		"bad json": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "not json")
		},
		"missing entry": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"result":{"links":[{"downloadType":"serverJar","downloadUrl":"https://example.com/server.jar"}]}}`)
		},
		"error status": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		},
	}
	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			useUpstream(t, handler)

			code, body := get(t, "/latest")

			if code != http.StatusBadGateway {
				t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
			}
		})
	}
}

func TestLatestUnreachableUpstreamReturnsBadGateway(t *testing.T) {
	upstream := useUpstream(t, func(w http.ResponseWriter, r *http.Request) {})
	upstream.Close()

	code, body := get(t, "/latest")

	if code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
	}
}
