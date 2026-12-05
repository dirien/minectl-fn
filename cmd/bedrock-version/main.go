package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/mux"
)

// userAgent is sent on every upstream request. minecraft.net (Akamai) does not
// answer requests that use the default Go User-Agent.
const userAgent = "Mozilla/5.0"

// bedrockServerLinuxType is the downloadType of the Linux Bedrock server
// entry in the Mojang download links API.
const bedrockServerLinuxType = "serverBedrockLinux"

var (
	version string
	commit  string
)

var (
	// downloadURLFormat builds the Bedrock server download URL for a version.
	downloadURLFormat = "https://www.minecraft.net/bedrockdedicatedserver/bin-linux/bedrock-server-%s.zip"
	// downloadLinksURL is the Mojang API that lists the current download links.
	downloadLinksURL = "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links"
	// httpClient sends all upstream requests.
	httpClient = &http.Client{Timeout: 10 * time.Second}
)

type downloadLinks struct {
	Result struct {
		Links []struct {
			DownloadType string `json:"downloadType"`
			DownloadURL  string `json:"downloadUrl"`
		} `json:"links"`
	} `json:"result"`
}

func main() {
	println("minectl-fn - bedrock-versions")
	println(version + " " + commit)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
		log.Printf("No port specified, defaulting to %s", port)
	}

	log.Printf("Listening on port %s", port)
	err := http.ListenAndServe(":"+port, newRouter())
	if err != nil {
		log.Fatal(err)
	}
}

func newRouter() *mux.Router {
	r := mux.NewRouter()
	r.HandleFunc("/latest", writeLatestDownloadURL)
	r.HandleFunc("/binary/{version}", func(writer http.ResponseWriter, request *http.Request) {
		writeDownloadURL(mux.Vars(request)["version"], writer)
	})
	return r
}

func newUpstreamRequest(method, url string) (*http.Request, error) {
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	return req, nil
}

func isSuccess(statusCode int) bool {
	return statusCode >= 200 && statusCode < 300
}

func writeURL(writer http.ResponseWriter, url string) {
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	if _, err := writer.Write([]byte(url)); err != nil {
		log.Printf("failed to write response: %v", err)
	}
}

func writeLatestDownloadURL(writer http.ResponseWriter, _ *http.Request) {
	req, err := newUpstreamRequest(http.MethodGet, downloadLinksURL)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	res, err := httpClient.Do(req)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadGateway)
		return
	}
	defer closeBody(res.Body)

	if !isSuccess(res.StatusCode) {
		http.Error(writer, fmt.Sprintf("download links returned status %d", res.StatusCode), http.StatusBadGateway)
		return
	}

	var links downloadLinks
	if err := json.NewDecoder(res.Body).Decode(&links); err != nil {
		http.Error(writer, fmt.Sprintf("failed to decode download links: %v", err), http.StatusBadGateway)
		return
	}

	for _, link := range links.Result.Links {
		if link.DownloadType == bedrockServerLinuxType && link.DownloadURL != "" {
			writeURL(writer, link.DownloadURL)
			return
		}
	}
	http.Error(writer, fmt.Sprintf("no %s entry in download links", bedrockServerLinuxType), http.StatusBadGateway)
}

// closeBody closes an upstream response body and logs a failure.
func closeBody(body io.Closer) {
	if err := body.Close(); err != nil {
		log.Printf("failed to close upstream response body: %v", err)
	}
}

func writeDownloadURL(version string, writer http.ResponseWriter) {
	url := fmt.Sprintf(downloadURLFormat, version)
	req, err := newUpstreamRequest(http.MethodHead, url)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := httpClient.Do(req)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadGateway)
		return
	}
	closeBody(res.Body)

	if !isSuccess(res.StatusCode) {
		http.Error(writer, fmt.Sprintf("server binary not found for version %s", version), http.StatusNotFound)
		return
	}
	writeURL(writer, url)
}
