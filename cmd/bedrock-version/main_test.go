package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

const (
	testVersion       = "1.26.66.1"
	testBinaryPath    = "/binary/" + testVersion
	browserUserAgent  = "Mozilla/5.0"
	upstreamLinksPath = "/api/v1.0/download/links"
)

// newTestService returns a service that sends all upstream requests to a fake
// upstream with handler.
func newTestService(t *testing.T, handler http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()

	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)

	return &service{
		downloadURLFormat: upstream.URL + "/bin-linux/bedrock-server-%s.zip",
		downloadLinksURL:  upstream.URL + upstreamLinksPath,
		client:            upstream.Client(),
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

	var gotMethod, gotPath, gotUserAgent string

	svc, upstream := newTestService(t, func(writer http.ResponseWriter, request *http.Request) {
		gotMethod, gotPath, gotUserAgent = request.Method, request.URL.Path, request.UserAgent()

		writer.WriteHeader(http.StatusOK)
	})

	code, body := get(t, svc, testBinaryPath)

	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusOK, body)
	}

	want := upstream.URL + "/bin-linux/bedrock-server-" + testVersion + ".zip"
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}

	if gotMethod != http.MethodHead {
		t.Errorf("upstream method = %q, want HEAD", gotMethod)
	}

	if gotPath != "/bin-linux/bedrock-server-"+testVersion+".zip" {
		t.Errorf("upstream path = %q", gotPath)
	}

	if gotUserAgent != browserUserAgent {
		t.Errorf("upstream User-Agent = %q, want %s", gotUserAgent, browserUserAgent)
	}
}

func TestBinaryKeepsLeadingZeros(t *testing.T) {
	t.Parallel()

	svc, upstream := newTestService(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})

	code, body := get(t, svc, "/binary/1.17.10.04")

	want := upstream.URL + "/bin-linux/bedrock-server-1.17.10.04.zip"
	if code != http.StatusOK || body != want {
		t.Errorf("got %d %q, want %d %q", code, body, http.StatusOK, want)
	}
}

func TestBinaryInvalidVersionReturnsBadRequest(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"latest", "1..2", "1.2.", "1.2-rc1"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			var called atomic.Bool

			svc, _ := newTestService(t, func(_ http.ResponseWriter, _ *http.Request) {
				called.Store(true)
			})

			code, body := get(t, svc, "/binary/"+version)

			if code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadRequest, body)
			}

			if called.Load() {
				t.Error("upstream was called for an invalid version")
			}
		})
	}
}

func TestDefaultDownloadURLUsesMinecraftNet(t *testing.T) {
	t.Parallel()

	want := "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-%s.zip"
	if got := newService().downloadURLFormat; got != want {
		t.Errorf("downloadURLFormat = %q, want %q", got, want)
	}
}

func TestBinaryUpstreamErrorStatusReturnsNotFound(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			svc, _ := newTestService(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(status)
			})

			code, body := get(t, svc, "/binary/0.0.0")

			if code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d (body %q)", code, http.StatusNotFound, body)
			}
		})
	}
}

func TestBinaryUnreachableUpstreamReturnsBadGateway(t *testing.T) {
	t.Parallel()

	svc, upstream := newTestService(t, func(_ http.ResponseWriter, _ *http.Request) {})
	upstream.Close()

	code, body := get(t, svc, testBinaryPath)

	if code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
	}
}

func TestLatestReturnsBedrockLinuxURL(t *testing.T) {
	t.Parallel()

	const want = "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-1.26.66.1.zip"

	var gotUserAgent string

	svc, _ := newTestService(t, func(writer http.ResponseWriter, request *http.Request) {
		gotUserAgent = request.UserAgent()

		writeBody(t, writer, `{"result":{"links":[
			{"downloadType":"serverBedrockWindows","downloadUrl":"https://example.com/win.zip"},
			{"downloadType":"serverBedrockLinux","downloadUrl":"`+want+`"},
			{"downloadType":"serverJar","downloadUrl":"https://example.com/server.jar"}
		]}}`)
	})

	code, body := get(t, svc, "/latest")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusOK, body)
	}

	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}

	if gotUserAgent != browserUserAgent {
		t.Errorf("upstream User-Agent = %q, want %s", gotUserAgent, browserUserAgent)
	}
}

func TestLatestUpstreamFailureReturnsBadGateway(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*testing.T) http.HandlerFunc{
		"bad json": func(t *testing.T) http.HandlerFunc {
			t.Helper()

			return func(writer http.ResponseWriter, _ *http.Request) {
				writeBody(t, writer, "not json")
			}
		},
		"missing entry": func(t *testing.T) http.HandlerFunc {
			t.Helper()

			return func(writer http.ResponseWriter, _ *http.Request) {
				writeBody(t, writer,
					`{"result":{"links":[{"downloadType":"serverJar","downloadUrl":"https://example.com/server.jar"}]}}`)
			}
		},
		"error status": func(t *testing.T) http.HandlerFunc {
			t.Helper()

			return func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusForbidden)
			}
		},
	}

	for name, newHandler := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, _ := newTestService(t, newHandler(t))

			code, body := get(t, svc, "/latest")

			if code != http.StatusBadGateway {
				t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
			}
		})
	}
}

func TestLatestUnreachableUpstreamReturnsBadGateway(t *testing.T) {
	t.Parallel()

	svc, upstream := newTestService(t, func(_ http.ResponseWriter, _ *http.Request) {})
	upstream.Close()

	code, body := get(t, svc, "/latest")

	if code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d (body %q)", code, http.StatusBadGateway, body)
	}
}
