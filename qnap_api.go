package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	qnapfs "github.com/fatelei/qnap-filestation/pkg/api"
	"github.com/fatelei/qnap-filestation/pkg/filestation"
)

// QNAPFileStationClient connects to QNAP NAS using File Station API v5
type QNAPFileStationClient struct {
	client   *qnapfs.Client
	service  *filestation.FileStationService
	host     string
	port     int
	useHTTPS bool
	logger   *Logger
}

// NewQNAPClient creates a new QNAP File Station API client
func NewQNAPClient(host, username, password string) *QNAPFileStationClient {
	return &QNAPFileStationClient{
		logger: NewLogger(1000),
	}
}

// Connect logs in to the QNAP NAS
func (q *QNAPFileStationClient) Connect() error {
	// Will be initialized when we have the config
	return nil
}

// Disconnect logs out from the QNAP NAS
func (q *QNAPFileStationClient) Disconnect() error {
	if q.client == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return q.client.Logout(ctx)
}

// Download downloads a file from QNAP NAS
func (q *QNAPFileStationClient) Download(remotePath, localPath string) error {
	if q.service == nil {
		return fmt.Errorf("not connected")
	}

	q.logger.Info(fmt.Sprintf("Download started: %s -> %s", remotePath, localPath))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	err := q.service.DownloadFile(ctx, remotePath, localPath, nil)
	if err != nil {
		q.logger.Error(fmt.Sprintf("Download failed: %s - %v", remotePath, err))
		return err
	}

	q.logger.Info(fmt.Sprintf("Download completed: %s", remotePath))
	return nil
}

// Upload uploads a file to QNAP NAS
func (q *QNAPFileStationClient) Upload(localPath, remotePath string) error {
	if q.service == nil {
		return fmt.Errorf("not connected")
	}

	q.logger.Info(fmt.Sprintf("Upload started: %s -> %s", localPath, remotePath))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	_, err := q.service.UploadFile(ctx, localPath, remotePath, nil)
	if err != nil {
		q.logger.Error(fmt.Sprintf("Upload failed: %s -> %s - %v", localPath, remotePath, err))
		return err
	}

	q.logger.Info(fmt.Sprintf("Upload completed: %s", remotePath))
	return nil
}

// Rename renames a file or folder
func (q *QNAPFileStationClient) Rename(oldPath, newPath string) error {
	if q.service == nil {
		return fmt.Errorf("not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Try to determine if it's a file or folder by checking the path
	// For simplicity, we'll use RenameFile which should work for both in most cases
	return q.service.RenameFile(ctx, oldPath, newPath)
}

// GetDownloadURL returns a direct download URL for a file
func (q *QNAPFileStationClient) GetDownloadURL(remotePath string) string {
	if q.client == nil {
		return ""
	}

	sid := q.client.GetSID()
	if sid == "" {
		return ""
	}

	// Build URL for direct download
	// Format: http://host:port/cgi-bin/filemanager/utilRequest.cgi?func=download&sid={sid}&isfolder=0&compress=0&source_path={dir}&source_file={file}&source_total=1

	scheme := "http"
	if q.useHTTPS {
		scheme = "https"
	}

	dir := filepath.Dir(remotePath)
	file := filepath.Base(remotePath)

	// URL encode the path and filename
	baseURL := fmt.Sprintf("%s://%s:%d/cgi-bin/filemanager/utilRequest.cgi", scheme, q.host, q.port)
	params := url.Values{}
	params.Set("func", "download")
	params.Set("sid", sid)
	params.Set("isfolder", "0")
	params.Set("compress", "0")
	params.Set("source_path", dir)
	params.Set("source_file", file)
	params.Set("source_total", "1")

	return baseURL + "?" + params.Encode()
}

// GetThumbnailURL returns a thumbnail URL for an image file
func (q *QNAPFileStationClient) GetThumbnailURL(remotePath string, size int) string {
	if q.client == nil {
		return ""
	}

	sid := q.client.GetSID()
	if sid == "" {
		return ""
	}

	// Build URL for thumbnail generation
	// QNAP uses func=get_thumb with path and name parameters
	// Format: http://host:port/cgi-bin/filemanager/utilRequest.cgi?func=get_thumb&sid={sid}&path={dir}&name={file}&size={size}

	scheme := "http"
	if q.useHTTPS {
		scheme = "https"
	}

	if size <= 0 {
		size = 1280 // default to HD size for preview
	}

	dir := filepath.Dir(remotePath)
	file := filepath.Base(remotePath)

	baseURL := fmt.Sprintf("%s://%s:%d/cgi-bin/filemanager/utilRequest.cgi", scheme, q.host, q.port)
	params := url.Values{}
	params.Set("func", "get_thumb")
	params.Set("sid", sid)
	params.Set("path", dir)
	params.Set("name", file)
	params.Set("size", strconv.Itoa(size))

	url := baseURL + "?" + params.Encode()
	q.logger.Info(fmt.Sprintf("Generated thumbnail URL for %s: %s", remotePath, url))
	return url
}

// ListFiles lists files in a directory
func (q *QNAPFileStationClient) ListFiles(path string) ([]FileInfo, error) {
	if q.service == nil {
		return nil, fmt.Errorf("not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Special handling for root path - list all shares
	if path == "/" {
		// Try get_tree with node=share_root
		q.logger.Info("Listing shares using get_tree with node=share_root")

		endpoint := "/cgi-bin/filemanager/utilRequest.cgi"
		params := map[string]string{
			"func":   "get_tree",
			"sid":    q.client.GetSID(),
			"is_iso": "0",
			"node":   "share_root",
		}

		resp, err := q.client.DoRequest(ctx, "GET", endpoint, params, nil)
		if err != nil {
			q.logger.Error(fmt.Sprintf("get_tree API call failed: %v", err))
			return nil, err
		}

		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			q.logger.Error(fmt.Sprintf("Failed to read response: %v", err))
			return nil, err
		}

		q.logger.Info(fmt.Sprintf("Raw get_tree response: %s", string(body)))

		// Parse the response - it's a direct array of share objects
		// Format: [{ "id": "/Public", "text": "Public", ... }, ...]
		type ShareNode struct {
			ID   string `json:"id"`
			Text string `json:"text"`
			Cls  string `json:"cls"`
			Icon string `json:"iconCls"`
		}

		var shares []ShareNode
		if err := json.Unmarshal(body, &shares); err != nil {
			q.logger.Error(fmt.Sprintf("Failed to parse share list: %v", err))
			return nil, fmt.Errorf("failed to parse share list: %w", err)
		}

		if len(shares) == 0 {
			q.logger.Warn("No shares found")
			return []FileInfo{}, nil
		}

		q.logger.Info(fmt.Sprintf("Found %d shares", len(shares)))

		var result []FileInfo
		for _, share := range shares {
			if share.ID == "" {
				continue
			}

			// Use the "text" field as the name, and "id" as the path
			shareName := share.Text
			if shareName == "" {
				shareName = share.ID
			}

			q.logger.Info(fmt.Sprintf("Share: name=%s, path=%s", shareName, share.ID))

			result = append(result, FileInfo{
				Name:    shareName,
				Path:    share.ID,
				Size:    0,
				IsDir:   true,
				ModTime: time.Now().Format(time.RFC3339),
			})
		}

		q.logger.Info(fmt.Sprintf("Returning %d shares", len(result)))
		return result, nil
	}

	files, err := q.service.ListFiles(ctx, path, &filestation.ListOptions{
		Limit: 1000,
	})
	if err != nil {
		return nil, err
	}

	if files == nil {
		return []FileInfo{}, nil
	}

	result := make([]FileInfo, 0, len(files))
	for _, item := range files {
		name := item.Name()
		size := item.Size()
		itemPath := item.Path

		// Build path if item.Path is empty or doesn't start with the current path
		if itemPath == "" {
			itemPath = strings.TrimSuffix(path, "/") + "/" + name
		} else if !strings.HasPrefix(itemPath, path) {
			// If item.Path doesn't start with current path, build full path
			itemPath = strings.TrimSuffix(path, "/") + "/" + name
		}

		if itemPath == "" {
			continue
		}

		result = append(result, FileInfo{
			Name:    name,
			Path:    itemPath,
			Size:    size,
			IsDir:   item.IsFolder == 1,
			ModTime: time.Unix(item.EpochMT, 0).Format(time.RFC3339),
		})
	}

	return result, nil
}

// GetFileInfo gets information about a specific file
func (q *QNAPFileStationClient) GetFileInfo(path string) (*FileInfo, error) {
	if q.service == nil {
		return nil, fmt.Errorf("not connected")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	files, err := q.service.ListFiles(ctx, path, &filestation.ListOptions{
		Limit: 1,
	})
	if err != nil {
		return nil, err
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("file not found")
	}

	item := files[0]
	// Parse file size from string to int64
	size := int64(0)
	if item.FileSize != "" {
		s, _ := strconv.ParseInt(item.FileSize, 10, 64)
		size = s
	}

	return &FileInfo{
		Name:    item.Name(),
		Path:    item.Path,
		Size:    size,
		IsDir:   item.IsFolder == 1,
		ModTime: time.Unix(item.EpochMT, 0).Format(time.RFC3339),
	}, nil
}

// CreateFolder creates a new folder
func (q *QNAPFileStationClient) CreateFolder(path string) error {
	if q.service == nil {
		return fmt.Errorf("not connected")
	}

	q.logger.Info(fmt.Sprintf("Creating folder: %s", path))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := q.service.CreateFolder(ctx, path)
	if err != nil {
		q.logger.Error(fmt.Sprintf("Failed to create folder: %s - %v", path, err))
		return err
	}

	q.logger.Info(fmt.Sprintf("Folder created successfully: %s", path))
	return nil
}

// Delete deletes a file or folder
func (q *QNAPFileStationClient) Delete(path string) error {
	if q.service == nil {
		return fmt.Errorf("not connected")
	}

	q.logger.Info(fmt.Sprintf("Deleting: %s", path))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Try to determine if it's a file or folder
	files, err := q.service.ListFiles(ctx, filepath.Dir(path), &filestation.ListOptions{
		Limit: 100,
	})
	if err != nil {
		q.logger.Warn(fmt.Sprintf("Failed to list parent directory: %v, trying direct deletion", err))
		// If listing fails, try both methods
		err1 := q.service.DeleteFile(ctx, path)
		if err1 == nil {
			q.logger.Info(fmt.Sprintf("Deleted successfully: %s", path))
			return nil
		}
		err2 := q.service.DeleteFolder(ctx, path)
		if err2 == nil {
			q.logger.Info(fmt.Sprintf("Deleted successfully: %s", path))
			return nil
		}
		q.logger.Error(fmt.Sprintf("Delete failed: %s - file error: %v, folder error: %v", path, err1, err2))
		return fmt.Errorf("delete failed: %w", err2)
	}

	// Look for the item in the listing
	baseName := filepath.Base(path)
	isFolder := false
	found := false
	for _, f := range files {
		if f.Name() == baseName {
			isFolder = f.IsFolder == 1
			found = true
			break
		}
	}

	if !found {
		q.logger.Warn(fmt.Sprintf("Warning: Item not found in listing: %s", baseName))
	}

	// Use the appropriate delete method
	if isFolder {
		err = q.service.DeleteFolder(ctx, path)
	} else {
		err = q.service.DeleteFile(ctx, path)
	}

	if err != nil {
		q.logger.Error(fmt.Sprintf("Delete failed: %s - %v", path, err))
		return err
	}

	q.logger.Info(fmt.Sprintf("Deleted successfully: %s", path))
	return nil
}

// InitializeClient initializes the QNAP client with config
func (q *QNAPFileStationClient) InitializeClient(host, username, password string) error {
	// Parse the host string to extract protocol, hostname and port
	// Supported formats:
	// - "http://192.168.3.56:5000"
	// - "https://192.168.3.56:5000"
	// - "192.168.3.56:5000"

	hostOnly := host
	port := int(0) // 0 means port not specified
	useHTTPS := false

	// Check protocol
	if strings.HasPrefix(hostOnly, "https://") {
		useHTTPS = true
		hostOnly = strings.TrimPrefix(hostOnly, "https://")
	} else if strings.HasPrefix(hostOnly, "http://") {
		hostOnly = strings.TrimPrefix(hostOnly, "http://")
	}

	// Extract port if present
	if strings.Contains(hostOnly, ":") {
		parts := strings.Split(hostOnly, ":")
		hostOnly = parts[0]
		portStr := parts[1]
		p, err := strconv.Atoi(portStr)
		if err != nil {
			return fmt.Errorf("invalid port number: %s", portStr)
		}
		port = p
	}

	if port == 0 {
		return fmt.Errorf("port number is required, please specify address in format: host:port (e.g., 192.168.3.56:5000)")
	}

	// Store connection info for URL generation
	q.host = hostOnly
	q.port = port
	q.useHTTPS = useHTTPS

	client, err := qnapfs.NewClient(&qnapfs.Config{
		Host:     hostOnly,
		Port:     port,
		Username: username,
		Password: password,
		Insecure: !useHTTPS,
	})
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	// Login
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.Login(ctx); err != nil {
		q.logger.Error(fmt.Sprintf("Login failed: %s@%s:%d - %v", username, hostOnly, port, err))
		return fmt.Errorf("login failed: %w", err)
	}

	q.logger.Info(fmt.Sprintf("Connected to QNAP NAS: %s@%s:%d", username, hostOnly, port))

	// Create file station service
	service := filestation.NewFileStationService(client)
	if service == nil {
		q.logger.Error("Failed to create FileStation service: service is nil")
		return fmt.Errorf("failed to create FileStation service: service is nil")
	}

	// Store the client and service
	q.client = client
	q.service = service

	return nil
}
