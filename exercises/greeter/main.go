package main

import (
	_ "embed"
	"log"
	"net/http"
	"os"
)

func main() {
	port := mustEnv("PORT")

	http.HandleFunc("/", VersionHandler)
	http.HandleFunc("/health", HealthHandler)

	log.Println("Server started in port " + port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func mustEnv(name string) string {
	v := os.Getenv(name)
	if v == "" {
		log.Fatalf("missing required environment variable %s", name)
	}
	return v
}

func VersionHandler(w http.ResponseWriter, r *http.Request) {
	version := mustEnv("VERSION")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Hello from version " + version))
}

func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK\nV1"))
}
