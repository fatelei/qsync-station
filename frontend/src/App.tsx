import { useState, useEffect } from 'react';
import './App.css';
import {
  Connect,
  Disconnect,
  IsConnected,
  ListFiles,
  Download,
  Upload,
  CreateFolder,
  Delete,
  GetStreamURL,
  SelectLocalFolder,
  SelectLocalFile,
  GetLogs,
  ClearLogs,
} from '../wailsjs/go/main/App';
import { main } from '../wailsjs/go/models';

type PreviewType = 'image' | 'video' | 'audio' | 'thumbnail' | null;

function getPreviewType(name: string): PreviewType {
  const ext = name.toLowerCase().split('.').pop() || '';

  // RAW photos - use thumbnail preview
  if (['arw', 'cr2', 'cr3', 'nef', 'nrw', 'orf', 'raf', 'dng', 'sr2', 'srf', 'pef', 'kdc'].includes(ext)) return 'thumbnail';

  // Images (common formats)
  if (['jpg', 'jpeg', 'png', 'gif', 'webp', 'bmp', 'svg', 'tif', 'tiff', 'heic', 'heif', 'ico'].includes(ext)) return 'image';

  // Videos
  if (['mp4', 'webm', 'mkv', 'avi', 'mov', 'm4v', 'wmv', 'flv', '3gp', 'ts', 'm3u8'].includes(ext)) return 'video';

  // Audio
  if (['mp3', 'wav', 'flac', 'ogg', 'm4a', 'aac', 'wma', 'opus'].includes(ext)) return 'audio';

  return null;
}

function App() {
  const [connected, setConnected] = useState(false);
  const [config, setConfig] = useState({
    host: '',
    port: 5000,
    username: '',
    password: '',
  });
  const [currentPath, setCurrentPath] = useState('/');
  const [files, setFiles] = useState<main.FileInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [downloadPath, setDownloadPath] = useState('');

  const [previewUrl, setPreviewUrl] = useState('');
  const [previewType, setPreviewType] = useState<PreviewType>(null);
  const [previewName, setPreviewName] = useState('');

  const [downloading, setDownloading] = useState(false);
  const [downloadMessage, setDownloadMessage] = useState('');

  // Confirm dialog state
  const [confirmDialog, setConfirmDialog] = useState<{
    show: boolean;
    title: string;
    message: string;
    onConfirm: () => void;
  }>({ show: false, title: '', message: '', onConfirm: () => {} });

  // Input dialog state
  const [inputDialog, setInputDialog] = useState<{
    show: boolean;
    title: string;
    label: string;
    placeholder: string;
    onSubmit: (value: string) => void;
  }>({ show: false, title: '', label: '', placeholder: '', onSubmit: () => {} });
  const [inputValue, setInputValue] = useState('');

  // Log viewer state
  const [showLogs, setShowLogs] = useState(false);
  const [logs, setLogs] = useState<main.LogEntry[]>([]);

  useEffect(() => {
    // Check connection status and verify it's actually working
    let mounted = true;
    const checkAndRestoreConnection = async () => {
      const isConnected = await IsConnected();
      if (!mounted) return;
      setConnected(isConnected);

      // Try to load files to verify connection is real
      let actuallyConnected = isConnected;
      if (isConnected) {
        try {
          await ListFiles('/');
        } catch (e) {
          // Connection is stale, need to reconnect
          if (!mounted) return;
          actuallyConnected = false;
          setConnected(false);
        }
      }

      // Load saved config and auto-connect if needed
      const savedConfig = localStorage.getItem('qnap-config');
      if (savedConfig && mounted) {
        try {
          const parsed = JSON.parse(savedConfig);
          setConfig(parsed);
          // Auto-connect if we have saved credentials and not actually connected
          if (parsed.host && parsed.username && parsed.password && !actuallyConnected) {
            await handleConnectWithConfig(parsed);
          } else if (actuallyConnected) {
            // Already connected, load files
            await loadFiles('/');
          }
        } catch (e) {
          console.error('Failed to load saved config:', e);
        }
      }
    };

    checkAndRestoreConnection();
    return () => { mounted = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleConnectWithConfig = async (cfg: typeof config) => {
    setLoading(true);
    setError('');
    try {
      await Connect(cfg);
      setConnected(true);
      // Save config to local storage (excluding password for security)
      const configToSave = {
        host: cfg.host,
        port: cfg.port,
        username: cfg.username,
        password: cfg.password, // Save password for auto-connect
      };
      localStorage.setItem('qnap-config', JSON.stringify(configToSave));
      // Start from root directory to see all shares
      await loadFiles('/');
    } catch (e: any) {
      setError('连接失败: ' + e);
    } finally {
      setLoading(false);
    }
  };

  const handleConnect = async () => {
    await handleConnectWithConfig(config);
  };

  const handleDisconnect = () => {
    Disconnect();
    setConnected(false);
    setFiles([]);
    setCurrentPath('/');
    // Clear saved config from local storage
    localStorage.removeItem('qnap-config');
  };

  const loadFiles = async (path: string) => {
    // Check if still connected before loading
    const isConnected = await IsConnected();
    if (!isConnected) {
      setError('连接已断开，请重新连接');
      setConnected(false);
      return;
    }

    setLoading(true);
    try {
      const result = await ListFiles(path);
      setFiles(result || []);
      setCurrentPath(path);
    } catch (e: any) {
      setError('加载文件失败: ' + e);
    } finally {
      setLoading(false);
    }
  };

  const handleFileClick = (file: main.FileInfo) => {
    if (file.isDir) {
      loadFiles(file.path);
    }
  };

  const handlePreview = async (file: main.FileInfo) => {
    const type = getPreviewType(file.name);
    if (!type) {
      setError('该文件类型不支持预览');
      return;
    }

    try {
      // Use GetStreamURL for all previews - it will handle RAW thumbnails via proxy
      const url = await GetStreamURL(file.path);
      console.log('[Preview] File:', file.name, 'Type:', type);
      console.log('[Preview] Generated URL:', url);
      if (!url) {
        setError('无法获取预览链接');
        return;
      }
      setPreviewUrl(url);
      // For RAW photos, display as regular image (thumbnail will be served by proxy)
      setPreviewType(type === 'thumbnail' ? 'image' : type);
      setPreviewName(file.name);
    } catch (e: any) {
      console.error('[Preview] Error:', e);
      setError('获取预览链接失败: ' + e);
    }
  };

  const closePreview = () => {
    setPreviewUrl('');
    setPreviewType(null);
    setPreviewName('');
  };

  const handleDownload = async (file: main.FileInfo) => {
    let folder = downloadPath;
    if (!folder) {
      folder = await SelectLocalFolder();
      if (!folder) return;
      setDownloadPath(folder);
    }
    const localPath = `${folder}/${file.name}`;

    setDownloading(true);
    setDownloadMessage('正在下载 ' + file.name + '...');
    setError('');
    try {
      await Download(file.path, localPath);
      setDownloading(false);
      setDownloadMessage('✓ 下载完成: ' + localPath);
      setTimeout(() => setDownloadMessage(''), 5000);
    } catch (e: any) {
      setDownloading(false);
      setDownloadMessage('');
      setError('下载失败: ' + e);
    }
  };

  const handleUpload = async () => {
    const localFile = await SelectLocalFile();
    if (!localFile) return;
    
    const fileName = localFile.split('/').pop() || localFile.split('\\').pop();
    const remotePath = `${currentPath}/${fileName}`;
    
    setLoading(true);
    try {
      await Upload(localFile, remotePath);
      await loadFiles(currentPath);
      alert('上传完成');
    } catch (e: any) {
      setError('上传失败: ' + e);
    } finally {
      setLoading(false);
    }
  };

  const showConfirm = (title: string, message: string, onConfirm: () => void) => {
    setConfirmDialog({ show: true, title, message, onConfirm });
  };

  const closeConfirm = () => {
    setConfirmDialog({ show: false, title: '', message: '', onConfirm: () => {} });
  };

  const showInput = (title: string, label: string, placeholder: string, onSubmit: (value: string) => void) => {
    setInputValue('');
    setInputDialog({ show: true, title, label, placeholder, onSubmit });
  };

  const closeInputDialog = () => {
    setInputDialog({ show: false, title: '', label: '', placeholder: '', onSubmit: () => {} });
    setInputValue('');
  };

  const handleCreateFolder = async () => {
    console.log('[CreateFolder] Current path:', currentPath);
    showInput(
      '新建文件夹',
      '文件夹名称',
      '请输入文件夹名称',
      async (name) => {
        if (!name || name.trim() === '') {
          setError('文件夹名称不能为空');
          setTimeout(() => setError(''), 2000);
          return;
        }

        console.log('[CreateFolder] Creating folder:', name.trim(), 'in path:', currentPath);
        closeInputDialog();
        setLoading(true);
        setError('');
        try {
          const folderPath = `${currentPath}/${name.trim()}`;
          console.log('[CreateFolder] Full path:', folderPath);
          await CreateFolder(folderPath);
          console.log('[CreateFolder] Success, reloading files');
          await loadFiles(currentPath);
        } catch (e: any) {
          console.error('[CreateFolder] Error:', e);
          setError('创建文件夹失败: ' + e);
        } finally {
          setLoading(false);
        }
      }
    );
  };

  const handleDelete = async (file: main.FileInfo) => {
    console.log('[Delete] Clicked for file:', file.name);

    // Show custom confirm dialog
    const message = file.isDir
      ? `确定要删除文件夹 "${file.name}" 吗？\n\n警告：文件夹及其所有内容将被永久删除！`
      : `确定要删除文件 "${file.name}" 吗？\n\n此操作无法撤销！`;

    showConfirm('确认删除', message, async () => {
      console.log('[Delete] Proceeding with deletion');
      setLoading(true);
      setError('');
      closeConfirm();
      try {
        await Delete(file.path);
        console.log('[Delete] Success, reloading files');
        await loadFiles(currentPath);
      } catch (e: any) {
        console.error('[Delete] Error:', e);
        setError('删除失败: ' + e);
      } finally {
        setLoading(false);
      }
    });
  };

  const goUp = () => {
    // Don't allow going up from root
    if (currentPath === '/') {
      return;
    }

    const parent = currentPath.split('/').slice(0, -1).join('/') || '/';
    loadFiles(parent);
  };

  const formatSize = (size: number) => {
    if (size < 1024) return size + ' B';
    if (size < 1024 * 1024) return (size / 1024).toFixed(1) + ' KB';
    if (size < 1024 * 1024 * 1024) return (size / 1024 / 1024).toFixed(1) + ' MB';
    return (size / 1024 / 1024 / 1024).toFixed(1) + ' GB';
  };

  const canPreview = (file: main.FileInfo) => {
    if (file.isDir) return false;
    const type = getPreviewType(file.name);
    return type !== null;
  };

  const handleShowLogs = async () => {
    try {
      const logEntries = await GetLogs();
      setLogs(logEntries);
      setShowLogs(true);
    } catch (e: any) {
      console.error('Failed to load logs:', e);
    }
  };

  const handleCloseLogs = () => {
    setShowLogs(false);
  };

  const handleRefreshLogs = async () => {
    try {
      const logEntries = await GetLogs();
      setLogs(logEntries);
    } catch (e: any) {
      console.error('Failed to refresh logs:', e);
    }
  };

  const handleClearLogs = async () => {
    try {
      await ClearLogs();
      setLogs([]);
    } catch (e: any) {
      console.error('Failed to clear logs:', e);
    }
  };

  const getLogLevelColor = (level: string) => {
    switch (level) {
      case 'ERROR': return '#c5221f';
      case 'WARN': return '#f57c00';
      case 'INFO': return '#1976d2';
      case 'DEBUG': return '#666';
      default: return '#333';
    }
  };

  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && previewUrl) {
        closePreview();
      }
    };
    window.addEventListener('keydown', handleEsc);
    return () => window.removeEventListener('keydown', handleEsc);
  }, [previewUrl]);

  if (!connected) {
    return (
      <div className="app">
        <div className="config-panel">
          <h1>QSync Station</h1>
          <h2>连接 QNAP File Station API</h2>

          <div className="form-group">
            <label>主机地址</label>
            <input
              type="text"
              placeholder="192.168.3.56"
              value={config.host}
              onChange={(e) => setConfig({ ...config, host: e.target.value })}
            />
          </div>

          <div className="form-group">
            <label>端口</label>
            <input
              type="number"
              placeholder="5000"
              value={config.port}
              onChange={(e) => setConfig({ ...config, port: parseInt(e.target.value) || 5000 })}
            />
          </div>

          <div className="form-group">
            <label>用户名</label>
            <input
              type="text"
              placeholder="admin"
              value={config.username}
              onChange={(e) => setConfig({ ...config, username: e.target.value })}
            />
          </div>

          <div className="form-group">
            <label>密码</label>
            <input
              type="password"
              placeholder="密码"
              value={config.password}
              onChange={(e) => setConfig({ ...config, password: e.target.value })}
            />
          </div>
          
          {error && <div className="error">{error}</div>}
          
          <button onClick={handleConnect} disabled={loading} className="btn-primary">
            {loading ? '连接中...' : '连接'}
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="app">
      <div className="header">
        <h1>QSync Station</h1>
        <div className="header-actions">
          <button onClick={handleShowLogs} className="btn-secondary">📋 查看日志</button>
          <button onClick={handleDisconnect} className="btn-secondary">断开连接</button>
        </div>
      </div>

      <div className="toolbar">
        <span className="path">📁 {currentPath}</span>
        <div className="actions">
          <button onClick={goUp} disabled={currentPath === '/'}>⬆️ 上级</button>
          <button onClick={() => loadFiles(currentPath)}>🔄 刷新</button>
          <button onClick={handleUpload}>📤 上传</button>
          <button onClick={handleCreateFolder}>📁 新建文件夹</button>
        </div>
      </div>

      {error && <div className="error">{error}</div>}
      {(downloading || downloadMessage) && (
        <div className={`download-status ${downloading ? 'downloading' : 'download-complete'}`}>
          {downloading && <div className="loading-spinner"></div>}
          {downloadMessage || '正在下载...'}
        </div>
      )}

      {loading ? (
        <div className="skeleton-table">
          <table>
            <thead>
              <tr>
                <th style={{ width: '350px' }}>名称</th>
                <th style={{ width: '120px', textAlign: 'right' }}>大小</th>
                <th style={{ width: '180px' }}>修改时间</th>
                <th style={{ width: '200px' }}>操作</th>
              </tr>
            </thead>
            <tbody>
              {[1, 2, 3, 4, 5, 6, 7, 8].map((i) => (
                <tr key={i}>
                  <td><div className="skeleton-cell"></div></td>
                  <td><div className="skeleton-cell"></div></td>
                  <td><div className="skeleton-cell"></div></td>
                  <td><div className="skeleton-cell"></div></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="file-list">
          <table style={{ tableLayout: 'fixed', width: '100%' }}>
            <thead>
              <tr>
                <th style={{ width: '350px', textAlign: 'left' }}>名称</th>
                <th style={{ width: '120px', textAlign: 'right' }}>大小</th>
                <th style={{ width: '180px', textAlign: 'left' }}>修改时间</th>
                <th style={{ width: '200px', textAlign: 'left' }}>操作</th>
              </tr>
            </thead>
            <tbody>
              {files.length === 0 ? (
                <tr>
                  <td colSpan={4} className="empty-state">
                    <div className="empty-icon">📭</div>
                    <div className="empty-text">
                      {currentPath === '/' ? '没有找到共享文件夹。请检查您的 QNAP 权限设置。' : '此文件夹为空'}
                    </div>
                  </td>
                </tr>
              ) : (
                files.map((file) => {
                  return (
                    <tr key={file.path}>
                      <td style={{ width: '350px', textAlign: 'left' }} onClick={() => handleFileClick(file)} className="file-name">
                        {file.isDir ? '📁' : '📄'} {file.name}
                      </td>
                      <td style={{ width: '120px', textAlign: 'right', color: '#666', fontSize: '13px' }}>
                        {file.isDir ? '-' : formatSize(file.size)}
                      </td>
                      <td style={{ width: '180px', textAlign: 'left', color: '#666', fontSize: '13px' }}>
                        {new Date(file.modTime).toLocaleString()}
                      </td>
                      <td style={{ width: '200px', textAlign: 'left' }} className="file-actions">
                        {canPreview(file) && (
                          <button onClick={() => handlePreview(file)}>预览</button>
                        )}
                        {!file.isDir && (
                          <button onClick={() => handleDownload(file)}>下载</button>
                        )}
                        <button onClick={() => handleDelete(file)} className="btn-danger">删除</button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      )}

      {previewUrl && (
        <div className="preview-modal" onClick={closePreview}>
          <div className="preview-content" onClick={(e) => e.stopPropagation()}>
            <div className="preview-header">
              <span>{previewName}</span>
              <button onClick={closePreview}>✕</button>
            </div>
            {(previewType === 'image' && getPreviewType(previewName) === 'thumbnail') && (
              <div style={{
                background: '#fff3cd',
                color: '#856404',
                padding: '10px',
                margin: '10px',
                borderRadius: '4px',
                fontSize: '14px',
                textAlign: 'center'
              }}>
                ⚠️ RAW 格式预览质量受限，请下载后使用专业软件查看完整画质
              </div>
            )}
            {previewType === 'video' && (
              <div style={{
                background: '#e7f3ff',
                color: '#004085',
                padding: '10px',
                margin: '10px',
                borderRadius: '4px',
                fontSize: '14px',
                textAlign: 'center'
              }}>
                💡 提示：如遇播放卡顿，建议下载后使用本地播放器观看
              </div>
            )}
            <div className="preview-body">
              {previewType === 'image' && (
                <img
                  src={previewUrl}
                  alt={previewName}
                  onLoad={() => console.log('[Preview] Image loaded successfully')}
                  onError={(e) => {
                    console.error('[Preview] Image failed to load:', e);
                    console.error('[Preview] Image src:', previewUrl);
                    const target = e.target as HTMLImageElement;
                    console.error('[Preview] Error event:', target);
                  }}
                />
              )}
              {previewType === 'video' && (
                <video
                  src={previewUrl}
                  controls
                  autoPlay
                  style={{ maxWidth: '100%', maxHeight: '80vh' }}
                  onError={(e) => {
                    console.error('[Preview] Video error:', e);
                    console.error('[Preview] Video URL:', previewUrl);
                  }}
                  onLoadStart={() => {
                    console.log('[Preview] Video loading:', previewUrl);
                  }}
                  onCanPlay={() => {
                    console.log('[Preview] Video can play');
                  }}
                />
              )}
              {previewType === 'audio' && (
                <audio
                  src={previewUrl}
                  controls
                  autoPlay
                  onError={(e) => {
                    console.error('[Preview] Audio error:', e);
                  }}
                />
              )}
            </div>
          </div>
        </div>
      )}

      {confirmDialog.show && (
        <div className="confirm-modal" onClick={closeConfirm}>
          <div className="confirm-content" onClick={(e) => e.stopPropagation()}>
            <div className="confirm-header">
              <h3>{confirmDialog.title}</h3>
            </div>
            <div className="confirm-body">
              <p style={{ whiteSpace: 'pre-line' }}>{confirmDialog.message}</p>
            </div>
            <div className="confirm-footer">
              <button onClick={closeConfirm} className="btn-secondary">取消</button>
              <button
                onClick={() => {
                  confirmDialog.onConfirm();
                }}
                className="btn-danger"
              >
                确认删除
              </button>
            </div>
          </div>
        </div>
      )}

      {inputDialog.show && (
        <div className="input-modal" onClick={closeInputDialog}>
          <div className="input-content" onClick={(e) => e.stopPropagation()}>
            <div className="input-header">
              <h3>{inputDialog.title}</h3>
            </div>
            <div className="input-body">
              <label>{inputDialog.label}</label>
              <input
                type="text"
                value={inputValue}
                onChange={(e) => setInputValue(e.target.value)}
                placeholder={inputDialog.placeholder}
                autoFocus
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && inputValue.trim()) {
                    inputDialog.onSubmit(inputValue.trim());
                  }
                }}
              />
            </div>
            <div className="input-footer">
              <button onClick={closeInputDialog} className="btn-secondary">取消</button>
              <button
                onClick={() => {
                  if (inputValue.trim()) {
                    inputDialog.onSubmit(inputValue.trim());
                  }
                }}
                className="btn-primary"
              >
                确定
              </button>
            </div>
          </div>
        </div>
      )}

      {showLogs && (
        <div className="log-modal" onClick={handleCloseLogs}>
          <div className="log-content" onClick={(e) => e.stopPropagation()}>
            <div className="log-header">
              <h3>系统日志</h3>
              <div className="log-header-actions">
                <button onClick={handleRefreshLogs} className="btn-secondary">🔄 刷新</button>
                <button onClick={handleClearLogs} className="btn-danger">🗑️ 清空</button>
                <button onClick={handleCloseLogs} className="btn-secondary">✕</button>
              </div>
            </div>
            <div className="log-body">
              {logs.length === 0 ? (
                <div className="log-empty">暂无日志</div>
              ) : (
                <table className="log-table">
                  <thead>
                    <tr>
                      <th>时间</th>
                      <th>级别</th>
                      <th>消息</th>
                    </tr>
                  </thead>
                  <tbody>
                    {logs.map((log, index) => (
                      <tr key={index}>
                        <td className="log-timestamp">{log.timestamp}</td>
                        <td className="log-level" style={{ color: getLogLevelColor(log.level) }}>
                          {log.level}
                        </td>
                        <td className="log-message">{log.message}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default App;
