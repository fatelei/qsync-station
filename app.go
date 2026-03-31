package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx    context.Context
	qnap   *QNAPFileStationClient
	proxy  *StreamProxy
	config *ConnectionConfig
	logger *Logger
}

func NewApp() *App {
	return &App{
		qnap:   nil,             // Will be initialized when connecting
		proxy:  nil,             // Will be created when connecting
		logger: NewLogger(1000), // Keep last 1000 log entries
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(ctx context.Context) {
	if a.proxy != nil {
		a.proxy.Stop()
	}
}

func (a *App) Connect(config ConnectionConfig) error {
	// Stop any existing proxy before reconnecting
	if a.proxy != nil {
		a.proxy.Stop()
		a.proxy = nil
	}

	// Build address from host and port
	address := fmt.Sprintf("%s:%d", config.Host, config.Port)

	// Store config for potential reconnection
	a.config = &config

	// Initialize QNAP API client as primary method
	a.qnap = NewQNAPClient(address, config.Username, config.Password)

	// Try to connect to QNAP API
	if qnapErr := a.qnap.InitializeClient(address, config.Username, config.Password); qnapErr != nil {
		return fmt.Errorf("QNAP API connection failed: %w", qnapErr)
	}

	// Start stream proxy
	a.proxy = NewStreamProxy(a.qnap)
	a.proxy.Start()

	return nil
}

func (a *App) Disconnect() {
	if a.proxy != nil {
		a.proxy.Stop()
		a.proxy = nil
	}
	if a.qnap != nil {
		a.qnap.Disconnect()
		a.qnap = nil
	}
	a.config = nil
}

func (a *App) IsConnected() bool {
	return a.qnap != nil
}

func (a *App) reconnect() error {
	if a.config == nil {
		return fmt.Errorf("no saved config for reconnection")
	}

	address := fmt.Sprintf("%s:%d", a.config.Host, a.config.Port)
	a.qnap = NewQNAPClient(address, a.config.Username, a.config.Password)

	if err := a.qnap.InitializeClient(address, a.config.Username, a.config.Password); err != nil {
		return err
	}

	// Restart stream proxy
	if a.proxy != nil {
		a.proxy.Stop()
	}
	a.proxy = NewStreamProxy(a.qnap)
	a.proxy.Start()

	return nil
}

func (a *App) ListFiles(path string) ([]FileInfo, error) {
	// Use QNAP API as primary method
	if a.qnap != nil {
		files, err := a.qnap.ListFiles(path)
		if err != nil {
			// Try to reconnect if we have saved config
			if a.config != nil {
				reconnectErr := a.reconnect()
				if reconnectErr == nil {
					// Retry the operation after successful reconnection
					files, retryErr := a.qnap.ListFiles(path)
					if retryErr != nil {
						return nil, retryErr
					}
					return files, nil
				}
			}
			return nil, err
		}
		return files, nil
	}

	// Try to reconnect if we have saved config
	if a.config != nil {
		if err := a.reconnect(); err != nil {
			return nil, fmt.Errorf("not connected and reconnection failed: %w", err)
		}
		files, err := a.qnap.ListFiles(path)
		if err != nil {
			return nil, err
		}
		return files, nil
	}

	return nil, fmt.Errorf("not connected")
}

func (a *App) Download(remotePath, localPath string) error {
	if a.qnap != nil {
		return a.qnap.Download(remotePath, localPath)
	}
	return fmt.Errorf("not connected")
}

func (a *App) Upload(localPath, remotePath string) error {
	if a.qnap != nil {
		return a.qnap.Upload(localPath, remotePath)
	}
	return fmt.Errorf("not connected")
}

func (a *App) CreateFolder(path string) error {
	// Use QNAP API as primary method
	if a.qnap != nil {
		return a.qnap.CreateFolder(path)
	}

	return fmt.Errorf("not connected")
}

func (a *App) Delete(path string) error {
	// Use QNAP API as primary method
	if a.qnap != nil {
		return a.qnap.Delete(path)
	}

	return fmt.Errorf("not connected")
}

func (a *App) Rename(oldPath, newPath string) error {
	if a.qnap != nil {
		return a.qnap.Rename(oldPath, newPath)
	}
	return fmt.Errorf("not connected")
}

func (a *App) GetFileInfo(path string) (*FileInfo, error) {
	// Use QNAP API as primary method
	if a.qnap != nil {
		return a.qnap.GetFileInfo(path)
	}

	return nil, fmt.Errorf("not connected")
}

func (a *App) GetStreamURL(remotePath string) string {
	if a.proxy != nil {
		return a.proxy.GetStreamURL(remotePath)
	}
	return ""
}

// GetThumbnailURL returns a thumbnail URL for an image file
func (a *App) GetThumbnailURL(remotePath string) string {
	if a.qnap != nil {
		return a.qnap.GetThumbnailURL(remotePath, 1280)
	}
	return ""
}

func (a *App) OpenFileWithDefaultApp(filePath string) error {
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", filePath)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", filePath)
	default: // linux
		cmd = exec.Command("xdg-open", filePath)
	}
	return cmd.Start()
}

func (a *App) OpenRemoteFile(remotePath string) error {
	if a.qnap == nil {
		return fmt.Errorf("not connected")
	}

	tempDir := os.TempDir()
	fileName := filepath.Base(remotePath)
	localPath := filepath.Join(tempDir, "qsync-station", fileName)

	if err := a.qnap.Download(remotePath, localPath); err != nil {
		return err
	}

	return a.OpenFileWithDefaultApp(localPath)
}

func (a *App) SelectLocalFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择下载目录",
	})
}

func (a *App) SelectLocalFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要上传的文件",
	})
}

// GetLogs returns all log entries
func (a *App) GetLogs() []LogEntry {
	return a.logger.GetEntries()
}

// ClearLogs clears all log entries
func (a *App) ClearLogs() {
	a.logger.Clear()
}
