// Package main serves the minectl install script.
package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/minectl-fn/internal/buildinfo"
	"github.com/minectl-fn/internal/httpserver"
)

//go:embed install.sh
var installShell string

func main() {
	info := buildinfo.Read()
	log.Printf("minectl-fn - install-script %s %s", info.Version, info.Commit)

	err := httpserver.ListenAndServe(context.Background(), newRouter())
	if err != nil {
		log.Fatal(err)
	}
}

func newRouter() *mux.Router {
	router := mux.NewRouter()
	router.HandleFunc("/", writeInstallShell)
	router.HandleFunc("/install.ps1", http.NotFound)

	return router
}

func writeInstallShell(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")

	_, err := writer.Write([]byte(installShell))
	if err != nil {
		log.Printf("failed to write response: %v", err)
	}
}
