// Package main serves the download URLs of the Minecraft Java server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/gorilla/mux"

	"github.com/minectl-fn/internal/buildinfo"
	"github.com/minectl-fn/internal/httpserver"
)

const (
	// versionManifestURL is the Mojang API that lists all Java server versions.
	versionManifestURL = "https://launchermeta.mojang.com/mc/game/version_manifest.json"

	// upstreamTimeout limits each upstream request.
	upstreamTimeout = 10 * time.Second
)

var errUpstreamStatus = errors.New("upstream returned an error status")

// JavaManifest is the Mojang version manifest.
type JavaManifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []struct {
		ID          string    `json:"id"`
		Type        string    `json:"type"`
		URL         string    `json:"url"`
		Time        time.Time `json:"time"`
		ReleaseTime time.Time `json:"releaseTime"`
	} `json:"versions"`
}

// MinecraftBinaryDetails holds the details of one Java server version.
type MinecraftBinaryDetails struct {
	Downloads struct {
		Server struct {
			Sha1 string `json:"sha1"`
			Size int    `json:"size"`
			URL  string `json:"url"`
		} `json:"server"`
	} `json:"downloads"`
	ID          string `json:"id"`
	JavaVersion struct {
		Component    string `json:"component"`
		MajorVersion int    `json:"majorVersion"`
	} `json:"javaVersion"`
	ReleaseTime time.Time `json:"releaseTime"`
	Time        time.Time `json:"time"`
	Type        string    `json:"type"`
}

// service answers requests with data from the Mojang upstream services.
type service struct {
	client      *resty.Client
	manifestURL string
}

func newService() *service {
	return &service{
		client:      resty.New().SetTimeout(upstreamTimeout),
		manifestURL: versionManifestURL,
	}
}

func main() {
	info := buildinfo.Read()
	log.Printf("minectl-fn - java-version %s %s", info.Version, info.Commit)

	err := httpserver.ListenAndServe(context.Background(), newService().router())
	if err != nil {
		log.Fatal(err)
	}
}

func (s *service) router() *mux.Router {
	router := mux.NewRouter()
	router.HandleFunc("/latest", s.getServerVersion)
	router.HandleFunc("/binary/{version}", s.getServerURL)

	return router
}

func (s *service) getServerURL(writer http.ResponseWriter, request *http.Request) {
	manifest, err := s.getVersionManifest(request.Context())
	if err != nil {
		http.Error(writer, err.Error(), http.StatusServiceUnavailable)

		return
	}

	s.writeDownloadURL(request.Context(), writer, manifest, mux.Vars(request)["version"])
}

func (s *service) getServerVersion(writer http.ResponseWriter, request *http.Request) {
	manifest, err := s.getVersionManifest(request.Context())
	if err != nil {
		http.Error(writer, err.Error(), http.StatusServiceUnavailable)

		return
	}

	s.writeDownloadURL(request.Context(), writer, manifest, manifest.Latest.Release)
}

// writeDownloadURL writes the server download URL of version. It writes 404
// when the manifest does not list the version or when the version has no
// server download.
func (s *service) writeDownloadURL(
	ctx context.Context,
	writer http.ResponseWriter,
	manifest *JavaManifest,
	version string,
) {
	detailsURL, found := manifest.detailsURL(version)
	if !found {
		writeNotFound(writer, version)

		return
	}

	var details MinecraftBinaryDetails

	err := s.getJSON(ctx, detailsURL, &details)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusServiceUnavailable)

		return
	}

	if details.Downloads.Server.URL == "" {
		writeNotFound(writer, version)

		return
	}

	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")

	_, err = writer.Write([]byte(details.Downloads.Server.URL))
	if err != nil {
		log.Printf("failed to write response: %v", err)
	}
}

// detailsURL returns the URL of the details of version. It reports false when
// the manifest does not list the version.
func (m *JavaManifest) detailsURL(version string) (string, bool) {
	for _, item := range m.Versions {
		if item.ID == version {
			return item.URL, true
		}
	}

	return "", false
}

// writeNotFound writes 404 for a version without a server binary.
func writeNotFound(writer http.ResponseWriter, version string) {
	http.Error(writer, "server binary not found for version "+version, http.StatusNotFound)
}

func (s *service) getVersionManifest(ctx context.Context) (*JavaManifest, error) {
	var manifest JavaManifest

	err := s.getJSON(ctx, s.manifestURL, &manifest)
	if err != nil {
		return nil, err
	}

	return &manifest, nil
}

// getJSON sends a GET request to url and decodes the JSON response into target.
func (s *service) getJSON(ctx context.Context, url string, target any) error {
	resp, err := s.client.R().SetContext(ctx).Get(url)
	if err != nil {
		return fmt.Errorf("get %s: %w", url, err)
	}

	if resp.IsError() {
		return fmt.Errorf("get %s: %w: %d", url, errUpstreamStatus, resp.StatusCode())
	}

	err = json.Unmarshal(resp.Body(), target)
	if err != nil {
		return fmt.Errorf("decode %s: %w", url, err)
	}

	return nil
}
