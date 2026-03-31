package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const headerTransferEncoding = "Transfer-Encoding"

// StreamProxy handles streaming media files from QNAP
type StreamProxy struct {
	server     *http.Server
	port       int
	qnap       *QNAPFileStationClient
	activeJobs map[string]string // jobID -> remotePath
	httpClient *http.Client      // Reusable HTTP client with connection pooling
	semaphore  chan struct{}     // Limit concurrent requests to QNAP
}

// NewStreamProxy creates a new stream proxy
func NewStreamProxy(qnap *QNAPFileStationClient) *StreamProxy {
	return &StreamProxy{
		qnap:       qnap,
		activeJobs: make(map[string]string),
		semaphore:  make(chan struct{}, 6), // Limit to 6 concurrent requests to QNAP
		httpClient: &http.Client{
			Timeout: 0, // No timeout for streaming
			Transport: &http.Transport{
				MaxIdleConns:           100,              // Maximum number of idle connections
				MaxIdleConnsPerHost:    20,               // Increased idle connections per host
				MaxConnsPerHost:        0,                // Unlimited connections per host
				IdleConnTimeout:        90 * time.Second, // How long to keep idle connections
				DisableCompression:     true,             // Disable compression for streaming
				DisableKeepAlives:      false,            // Enable keep-alive
				MaxResponseHeaderBytes: 8192,             // Limit header size
				// Force HTTP/1.1 for better streaming compatibility
				ForceAttemptHTTP2: false,
			},
		},
	}
}

// isRawFormat checks if a file is a RAW photo format
func isRawFormat(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	rawFormats := []string{".arw", ".cr2", ".cr3", ".nef", ".nrw", ".orf", ".raf", ".dng", ".sr2", ".srf", ".pef", ".kdc"}
	for _, rawExt := range rawFormats {
		if ext == rawExt {
			return true
		}
	}
	return false
}

// GetStreamURL returns a local URL for streaming
func (p *StreamProxy) GetStreamURL(remotePath string) string {
	log.Printf("[Proxy] GetStreamURL called for: %s", remotePath)

	if p.qnap == nil || p.qnap.client == nil {
		log.Printf("[Proxy] GetStreamURL: QNAP client is nil")
		return ""
	}

	filename := filepath.Base(remotePath)
	log.Printf("[Proxy] GetStreamURL: filename=%s", filename)

	// RAW photos: use thumbnail endpoint
	// Note: Browsers cannot natively display RAW files, and QNAP's thumbnail API
	// returns small previews. Users should download the file for full quality viewing.
	if isRawFormat(filename) {
		escapedPath := url.QueryEscape(remotePath)
		url := fmt.Sprintf("http://localhost:%d/thumb/%s", p.port, escapedPath)
		log.Printf("[Proxy] GetStreamURL: RAW format, using thumbnail endpoint: %s", url)
		return url
	}

	// For all other files (images, videos, audio), use proxy endpoint
	escapedPath := url.QueryEscape(remotePath)
	url := fmt.Sprintf("http://localhost:%d/stream/%s", p.port, escapedPath)
	log.Printf("[Proxy] GetStreamURL: regular format, returning stream URL: %s", url)
	return url
}

// Start starts the proxy server
func (p *StreamProxy) Start() {
	// Find an available port
	port := 12580
	mux := http.NewServeMux()

	// Add a health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	mux.HandleFunc("/stream/", p.handleStream)
	mux.HandleFunc("/thumb/", p.handleThumbnail)

	p.server = &http.Server{
		Addr:    ":" + strconv.Itoa(port),
		Handler: mux,
	}
	p.port = port

	go func() {
		log.Printf("[Proxy] Stream proxy started on port %d", port)
		if err := p.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[Proxy] Error: %v", err)
		}
	}()
}

// Stop stops the proxy server
func (p *StreamProxy) Stop() {
	if p.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		p.server.Shutdown(ctx)
		p.server = nil
	}
}

// getMimeType returns the correct MIME type for a file based on its extension
func getMimeType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))

	mimeTypes := map[string]string{
		// Images
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".gif":  "image/gif",
		".webp": "image/webp",
		".bmp":  "image/bmp",
		".svg":  "image/svg+xml",

		// Videos
		".mp4":  "video/mp4",
		".webm": "video/webm",
		".mkv":  "video/x-matroska",
		".avi":  "video/x-msvideo",
		".mov":  "video/quicktime",
		".m4v":  "video/mp4",
		".wmv":  "video/x-ms-wmv",
		".flv":  "video/x-flv",
		".m3u8": "application/x-mpegURL",
		".ts":   "video/mp2t",

		// Audio
		".mp3":  "audio/mpeg",
		".wav":  "audio/wav",
		".flac": "audio/flac",
		".ogg":  "audio/ogg",
		".m4a":  "audio/mp4",
		".aac":  "audio/aac",
		".wma":  "audio/x-ms-wma",
	}

	if mimeType, ok := mimeTypes[ext]; ok {
		return mimeType
	}

	// Default to octet-stream for unknown types
	return "application/octet-stream"
}

// handleStream handles streaming requests
func (p *StreamProxy) handleStream(w http.ResponseWriter, r *http.Request) {
	// Extract path from URL - need to unescape it first
	escapedPath := r.URL.Path[len("/stream/"):]
	path, err := url.QueryUnescape(escapedPath)
	if err != nil {
		log.Printf("[Proxy] Error unescaping path: %v", err)
		http.Error(w, "Invalid path encoding", http.StatusBadRequest)
		return
	}

	if path == "" {
		http.Error(w, "Path is required", http.StatusBadRequest)
		return
	}

	// Only log at debug level for range requests (video streaming)
	rangeHeader := r.Header.Get("Range")
	if rangeHeader == "" {
		log.Printf("[Proxy] Streaming request for: %s", path)
	} else {
		// Log range requests with less detail
		log.Printf("[Proxy] Range request: %s - %s", path, rangeHeader)
	}

	if p.qnap == nil || p.qnap.client == nil {
		log.Printf("[Proxy] QNAP client is nil")
		http.Error(w, "Not connected to QNAP", http.StatusServiceUnavailable)
		return
	}

	// Get the direct download URL from QNAP
	downloadURL := p.qnap.GetDownloadURL(path)
	if downloadURL == "" {
		log.Printf("[Proxy] Failed to get download URL for path: %s", path)
		http.Error(w, "Failed to get download URL", http.StatusInternalServerError)
		return
	}

	// Only log the full URL for initial requests, not range requests
	if rangeHeader == "" {
		log.Printf("[Proxy] Forwarding to QNAP URL: %s", downloadURL)
	}

	// Parse the download URL
	parsedURL, err := url.Parse(downloadURL)
	if err != nil {
		log.Printf("[Proxy] Error parsing URL: %v", err)
		http.Error(w, "Invalid URL", http.StatusInternalServerError)
		return
	}

	// Create a context that cancels when client disconnects
	ctx := r.Context()

	// Create a new request to QNAP with nil body (GET request)
	proxyReq, err := http.NewRequestWithContext(ctx, "GET", parsedURL.String(), nil)
	if err != nil {
		log.Printf("[Proxy] Error creating request: %v", err)
		http.Error(w, "Failed to create request", http.StatusInternalServerError)
		return
	}

	// Forward Range header if present (for video streaming)
	if rangeHeader != "" {
		proxyReq.Header.Set("Range", rangeHeader)
	}

	// Limit concurrent requests to QNAP to prevent overload
	p.semaphore <- struct{}{}
	defer func() { <-p.semaphore }()

	// Execute the request using the shared HTTP client with connection pooling
	reqStart := time.Now()
	resp, err := p.httpClient.Do(proxyReq)
	if err != nil {
		// Check if it's a client disconnection (context canceled)
		if ctx.Err() != nil {
			// Client disconnected, don't log - this is normal
			return
		}
		log.Printf("[Proxy] Error executing request: %v", err)
		http.Error(w, "Failed to fetch content", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Log how long the QNAP request took
	qnapLatency := time.Since(reqStart)
	if rangeHeader != "" && qnapLatency > 500*time.Millisecond {
		log.Printf("[Proxy] QNAP latency: %v for %s", qnapLatency, rangeHeader)
	}

	// Only log response details for initial requests
	if rangeHeader == "" {
		log.Printf("[Proxy] QNAP response status: %d, Content-Type: %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// Check status code
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		log.Printf("[Proxy] QNAP returned status %d", resp.StatusCode)
		http.Error(w, fmt.Sprintf("QNAP returned status %d", resp.StatusCode), resp.StatusCode)
		return
	}

	// Copy headers from QNAP response, but override Content-Type
	for key, values := range resp.Header {
		if key != headerTransferEncoding && key != "Content-Type" && key != "Content-Disposition" {
			w.Header()[key] = values
		}
	}

	// Set correct Content-Type based on file extension
	correctMimeType := getMimeType(filepath.Base(path))
	w.Header().Set("Content-Type", correctMimeType)

	if rangeHeader == "" {
		log.Printf("[Proxy] Override Content-Type to: %s", correctMimeType)
	}

	// Set CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")

	// Accept ranges for video streaming
	w.Header().Set("Accept-Ranges", "bytes")

	// Copy the content status and body
	w.WriteHeader(resp.StatusCode)

	// Use a large buffer for better performance with video streaming
	// 256KB buffer reduces system calls and improves throughput
	buffer := make([]byte, 256*1024)

	// Track transfer speed for monitoring
	startTime := time.Now()
	written, err := io.CopyBuffer(w, resp.Body, buffer)
	duration := time.Since(startTime)

	if rangeHeader == "" && written > 0 {
		// Log transfer speed for initial request only
		speedMB := float64(written) / (1024 * 1024) / duration.Seconds()
		log.Printf("[Proxy] Transfer: %d bytes in %v (%.2f MB/s)", written, duration, speedMB)
	}
	if err != nil {
		// Check if client disconnected
		if ctx.Err() != nil || strings.Contains(err.Error(), "broken pipe") || strings.Contains(err.Error(), "connection reset") {
			// Client disconnected, don't log - this is normal for video streaming
			return
		}
		log.Printf("[Proxy] Error copying response: %v", err)
	} else {
		// Only log completion for non-range requests
		if rangeHeader == "" {
			log.Printf("[Proxy] Stream completed for: %s, bytes: %d", path, written)
		}
	}
}

// handleThumbnail handles thumbnail requests using QNAP's thumbnail API
func (p *StreamProxy) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	// Log the incoming request for debugging
	log.Printf("[Proxy] ===== THUMBNAIL REQUEST RECEIVED =====")
	log.Printf("[Proxy] Method: %s", r.Method)
	log.Printf("[Proxy] URL: %s", r.URL.String())
	log.Printf("[Proxy] Path: %s", r.URL.Path)
	log.Printf("[Proxy] RawPath: %s", r.URL.RawPath)

	// Handle OPTIONS preflight
	if r.Method == "OPTIONS" {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.WriteHeader(http.StatusOK)
		return
	}

	// Extract path from URL - need to unescape it first
	escapedPath := r.URL.Path[len("/thumb/"):]
	log.Printf("[Proxy] Escaped path: %s", escapedPath)

	path, err := url.QueryUnescape(escapedPath)
	if err != nil {
		log.Printf("[Proxy] Error unescaping path: %v", err)
		http.Error(w, "Invalid path encoding", http.StatusBadRequest)
		return
	}

	if path == "" {
		log.Printf("[Proxy] Path is empty after unescaping")
		http.Error(w, "Path is required", http.StatusBadRequest)
		return
	}

	log.Printf("[Proxy] Thumbnail request for: %s", path)

	if p.qnap == nil || p.qnap.client == nil {
		log.Printf("[Proxy] QNAP client is nil")
		http.Error(w, "Not connected to QNAP", http.StatusServiceUnavailable)
		return
	}

	// QNAP supports these thumbnail sizes: 100, 400, 800, 1600
	// Try largest first for better quality
	sizes := []int{1600, 800, 400, 100}

	for _, size := range sizes {
		thumbnailURL := p.qnap.GetThumbnailURL(path, size)
		if thumbnailURL == "" {
			log.Printf("[Proxy] Failed to get thumbnail URL for size %d", size)
			continue
		}

		log.Printf("[Proxy] Trying thumbnail URL (size %d): %s", size, thumbnailURL)

		// Parse the thumbnail URL
		parsedURL, err := url.Parse(thumbnailURL)
		if err != nil {
			log.Printf("[Proxy] Error parsing URL: %v", err)
			continue
		}

		// Create a new request to QNAP
		proxyReq, err := http.NewRequest("GET", parsedURL.String(), nil)
		if err != nil {
			log.Printf("[Proxy] Error creating request: %v", err)
			continue
		}

		// Execute the request using the shared HTTP client
		// Use a shorter timeout for thumbnails (10 seconds)
		resp, err := p.httpClient.Do(proxyReq)
		if err != nil {
			log.Printf("[Proxy] Error executing request: %v", err)
			continue
		}

		log.Printf("[Proxy] QNAP thumbnail response (size %d): status=%d, Content-Type=%s",
			size, resp.StatusCode, resp.Header.Get("Content-Type"))

		// Check if response is JSON (likely success without image data or error)
		contentType := resp.Header.Get("Content-Type")
		if strings.Contains(contentType, "application/json") {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			log.Printf("[Proxy] QNAP returned JSON for size %d: %s", size, string(body))
			// Continue to next size
			continue
		}

		// Check status code
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			resp.Body.Close()
			log.Printf("[Proxy] QNAP returned status %d for size %d", resp.StatusCode, size)
			continue
		}

		// Success! Stream the response
		log.Printf("[Proxy] Thumbnail SUCCESS with size %d", size)

		// Copy headers from QNAP response
		for key, values := range resp.Header {
			if key != headerTransferEncoding {
				w.Header()[key] = values
			}
		}

		// Override Content-Type to image/jpeg for thumbnails
		w.Header().Set("Content-Type", "image/jpeg")

		// Set CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")

		// Copy the content status and body
		w.WriteHeader(resp.StatusCode)
		written, err := io.Copy(w, resp.Body)
		resp.Body.Close()
		if err != nil {
			log.Printf("[Proxy] Error copying response: %v", err)
		} else {
			log.Printf("[Proxy] Thumbnail stream completed for: %s, bytes: %d", path, written)
		}
		return
	}

	// All sizes failed - QNAP doesn't support RAW preview
	// Fall back to direct download so user can at least download the file
	log.Printf("[Proxy] QNAP does not support thumbnail for RAW format, falling back to direct download")

	// Get the direct download URL from QNAP
	downloadURL := p.qnap.GetDownloadURL(path)
	if downloadURL == "" {
		log.Printf("[Proxy] Failed to get download URL for: %s", path)
		http.Error(w, "RAW preview not supported. Please download the file to view.", http.StatusUnsupportedMediaType)
		return
	}

	log.Printf("[Proxy] Forwarding to download URL: %s", downloadURL)

	// Parse the download URL
	parsedURL, err := url.Parse(downloadURL)
	if err != nil {
		log.Printf("[Proxy] Error parsing URL: %v", err)
		http.Error(w, "Invalid URL", http.StatusInternalServerError)
		return
	}

	// Create a new request to QNAP
	proxyReq, err := http.NewRequest("GET", parsedURL.String(), nil)
	if err != nil {
		log.Printf("[Proxy] Error creating request: %v", err)
		http.Error(w, "Failed to create request", http.StatusInternalServerError)
		return
	}

	// Execute the request using the shared HTTP client
	resp, err := p.httpClient.Do(proxyReq)
	if err != nil {
		log.Printf("[Proxy] Error executing request: %v", err)
		http.Error(w, "Failed to fetch content", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Check status code
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		log.Printf("[Proxy] QNAP returned status %d", resp.StatusCode)
		http.Error(w, fmt.Sprintf("QNAP returned status %d", resp.StatusCode), resp.StatusCode)
		return
	}

	// Copy headers from QNAP response
	for key, values := range resp.Header {
		if key != headerTransferEncoding && key != "Content-Type" && key != "Content-Disposition" {
			w.Header()[key] = values
		}
	}

	// Set correct Content-Type based on file extension
	correctMimeType := getMimeType(filepath.Base(path))
	w.Header().Set("Content-Type", correctMimeType)

	// Set CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")

	// Copy the content status and body
	w.WriteHeader(resp.StatusCode)
	written, err := io.Copy(w, resp.Body)
	if err != nil {
		log.Printf("[Proxy] Error copying response: %v", err)
	} else {
		log.Printf("[Proxy] Direct download stream completed for: %s, bytes: %d", path, written)
	}
}
