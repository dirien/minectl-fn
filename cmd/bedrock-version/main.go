// Package main serves the download URLs of the Minecraft Bedrock server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"github.com/minectl-fn/internal/buildinfo"
	"github.com/minectl-fn/internal/httpserver"
)

const (
	// userAgent is sent on every upstream request. minecraft.net (Akamai) does
	// not answer requests that use the default Go User-Agent.
	userAgent = "Mozilla/5.0"

	// bedrockServerLinuxType is the downloadType of the Linux Bedrock server
	// entry in the Mojang download links API.
	bedrockServerLinuxType = "serverBedrockLinux"

	// defaultDownloadURLFormat builds the Bedrock server download URL for a version.
	defaultDownloadURLFormat = "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-%s.zip"

	// defaultDownloadLinksURL is the Mojang API that lists the current download links.
	defaultDownloadLinksURL = "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links"

	// versionAlphabet holds the only characters that a Bedrock version contains.
	versionAlphabet = "0123456789."

	// upstreamTimeout limits each upstream request.
	upstreamTimeout = 10 * time.Second
)

var errUpstreamStatus = errors.New("upstream returned an error status")

type downloadLinks struct {
	Result struct {
		Links []struct {
			DownloadType string `json:"downloadType"`
			DownloadURL  string `json:"downloadUrl"`
		} `json:"links"`
	} `json:"result"`
}

// service answers requests with data from the Mojang upstream services.
type service struct {
	// downloadURLFormat builds the Bedrock server download URL for a version.
	downloadURLFormat string
	// downloadLinksURL is the API that lists the current download links.
	downloadLinksURL string
	// client sends all upstream requests.
	client *http.Client
}

func newService() *service {
	return &service{
		downloadURLFormat: defaultDownloadURLFormat,
		downloadLinksURL:  defaultDownloadLinksURL,
		client: &http.Client{
			Transport:     nil,
			CheckRedirect: nil,
			Jar:           nil,
			Timeout:       upstreamTimeout,
		},
	}
}

func main() {
	info := buildinfo.Read()
	log.Printf("minectl-fn - bedrock-version %s %s", info.Version, info.Commit)

	err := httpserver.ListenAndServe(context.Background(), newService().router())
	if err != nil {
		log.Fatal(err)
	}
}

func (s *service) router() *mux.Router {
	router := mux.NewRouter()
	router.HandleFunc("/latest", s.writeLatestDownloadURL)
	router.HandleFunc("/binary/{version}", s.writeDownloadURL)

	return router
}

// sanitizeVersion checks that version contains only dot-separated decimal
// numbers, such as 1.17.10.04, and returns a copy that is built only from
// versionAlphabet. The copy is safe to put in an upstream URL and in the
// response. Leading zeros stay, because Mojang uses them in version numbers.
func sanitizeVersion(version string) (string, bool) {
	for part := range strings.SplitSeq(version, ".") {
		if part == "" {
			return "", false
		}
	}

	var sanitized strings.Builder

	for index := range len(version) {
		position := strings.IndexByte(versionAlphabet, version[index])
		if position < 0 {
			return "", false
		}

		sanitized.WriteByte(versionAlphabet[position])
	}

	return sanitized.String(), true
}

// do sends a request with method to url and returns the response when it has
// a success status. The caller must close the response body.
func (s *service) do(ctx context.Context, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", userAgent)

	res, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		closeBody(res)

		return nil, fmt.Errorf("%w: %d", errUpstreamStatus, res.StatusCode)
	}

	return res, nil
}

func closeBody(res *http.Response) {
	err := res.Body.Close()
	if err != nil {
		log.Printf("failed to close upstream response: %v", err)
	}
}

func writeURL(writer http.ResponseWriter, url string) {
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(http.StatusOK)

	_, err := writer.Write([]byte(url))
	if err != nil {
		log.Printf("failed to write response: %v", err)
	}
}

func (s *service) writeLatestDownloadURL(writer http.ResponseWriter, request *http.Request) {
	res, err := s.do(request.Context(), http.MethodGet, s.downloadLinksURL)
	if err != nil {
		http.Error(writer, "download links: "+err.Error(), http.StatusBadGateway)

		return
	}
	defer closeBody(res)

	var links downloadLinks

	err = json.NewDecoder(res.Body).Decode(&links)
	if err != nil {
		http.Error(writer, "failed to decode download links: "+err.Error(), http.StatusBadGateway)

		return
	}

	for _, link := range links.Result.Links {
		if link.DownloadType == bedrockServerLinuxType && link.DownloadURL != "" {
			writeURL(writer, link.DownloadURL)

			return
		}
	}

	http.Error(writer, "no "+bedrockServerLinuxType+" entry in download links", http.StatusBadGateway)
}

func (s *service) writeDownloadURL(writer http.ResponseWriter, request *http.Request) {
	version, ok := sanitizeVersion(mux.Vars(request)["version"])
	if !ok {
		http.Error(writer, "invalid version", http.StatusBadRequest)

		return
	}

	url := fmt.Sprintf(s.downloadURLFormat, version)

	res, err := s.do(request.Context(), http.MethodHead, url)
	if errors.Is(err, errUpstreamStatus) {
		http.Error(writer, "server binary not found for version "+version, http.StatusNotFound)

		return
	}

	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadGateway)

		return
	}

	closeBody(res)
	writeURL(writer, url)
}
