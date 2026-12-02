package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	applog "github.com/felipeestevanatto/wamux/pkg/applog"
	"github.com/felipeestevanatto/wamux/pkg/config"
	"gopkg.in/natefinch/lumberjack.v2"
)

const (
	// logQueueSize bounds how many formatted lines may wait for the writer.
	// Producers never block on a full queue: they fall back to a direct write,
	// so a line is never dropped because the disk is slow. 4096 keeps the
	// async path for bursts while reserving ~96 KB per instance, not 192 KB.
	logQueueSize = 4096

	// maxBatchBytes caps one buffered write. The writer goroutine keeps
	// appending queued lines until the queue is momentarily empty or this many
	// bytes accumulate, which turns a burst of lines into a handful of writes
	// instead of one syscall each. The buffer starts small (initialBatchBytes)
	// and grows only for a logger that actually produces a burst.
	maxBatchBytes = 256 * 1024

	// initialBatchBytes is the buffer a writer starts with. It grows on demand
	// up to maxBatchBytes, so a quiet instance keeps only a few KB.
	initialBatchBytes = 4 * 1024
)

type LoggerManager struct {
	config  *config.Config
	loggers map[string]*Logger
	// removed remembers deleted instances so a late background log cannot
	// recreate a writer goroutine after RemoveLogger. AllowLogger clears it when
	// an instance with the same id is created again.
	removed map[string]struct{}
	mu      sync.RWMutex
}

// Logger writes one instance's log lines to its own lumberjack file.
//
// Formatting and JSON encoding happen on the caller's goroutine; the encoded
// line is then handed to a per-logger writer goroutine over a buffered channel.
// This keeps the old behaviour (every line is persisted) while removing the
// serialisation that used to make concurrent logging slower than sequential
// logging, and while batching disk writes under load.
type Logger struct {
	config     *config.Config
	instanceId string
	writer     *lumberjack.Logger

	// writeMu serialises access to writer. It is held only for the duration of a
	// write, never across formatting or JSON encoding.
	writeMu sync.Mutex

	// queue carries encoded lines to the writer goroutine.
	queue chan []byte

	// flush lets a caller wait until everything queued so far has been written,
	// so the log viewer never misses the most recent lines.
	flush chan chan struct{}

	done      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool
	discard   bool
	wg        sync.WaitGroup

	// minLevel is the lowest level written (see levelRank). A line below it is
	// dropped before it is formatted, which is most of what logging costs.
	minLevel int
}

// levelRank orders the levels; config.LogLevel picks the minimum.
func levelRank(level string) int {
	switch level {
	case "DEBUG":
		return 0
	case "WARN":
		return 2
	case "ERROR":
		return 3
	}
	return 1 // INFO
}

// Enabled reports whether a line at level would be written, so a caller can
// skip building an expensive message.
func (l *Logger) Enabled(level string) bool {
	return l != nil && !l.discard && levelRank(level) >= l.minLevel
}

type LogEntry struct {
	Timestamp  time.Time       `json:"timestamp"`
	Level      string          `json:"level"`
	InstanceId string          `json:"instance_id"`
	Message    string          `json:"message"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
}

func NewLoggerManager(config *config.Config) *LoggerManager {
	// Garante que o diretório base de logs existe
	if err := os.MkdirAll(config.LogDirectory, 0755); err != nil {
		applog.Logger.LogError("Falha ao criar diretório base de logs: %v", err)
	}

	return &LoggerManager{
		config:  config,
		loggers: make(map[string]*Logger),
		removed: make(map[string]struct{}),
	}
}

func (lm *LoggerManager) GetLogger(instanceId string) *Logger {
	// The id becomes a directory name under LogDirectory. Instance ids are
	// normally UUIDs, but this method also takes internal labels such as
	// "startup"; reject anything that could escape the log root.
	if !safeLogID(instanceId) {
		return discardLogger
	}

	lm.mu.RLock()
	logger, exists := lm.loggers[instanceId]
	_, removed := lm.removed[instanceId]
	lm.mu.RUnlock()

	if exists {
		return logger
	}
	if removed {
		return discardLogger
	}

	lm.mu.Lock()
	defer lm.mu.Unlock()

	// Verificar novamente após obter o lock de escrita
	if logger, exists = lm.loggers[instanceId]; exists {
		return logger
	}
	if _, removed = lm.removed[instanceId]; removed {
		return discardLogger
	}

	// Criar novo logger para a instância
	logger = newLogger(instanceId, lm.config)
	lm.loggers[instanceId] = logger
	return logger
}

// discardLogger is returned for an instance that was deleted. A background
// goroutine that logs after deletion must not start another writer.
var discardLogger = &Logger{discard: true}

// AllowLogger clears the deleted marker when an instance id is created again.
func (lm *LoggerManager) AllowLogger(instanceId string) {
	lm.mu.Lock()
	delete(lm.removed, instanceId)
	lm.mu.Unlock()
}

// RemoveLogger closes and forgets an instance's logger. Without it, deleting an
// instance left its writer goroutine and buffers alive for the process lifetime.
func (lm *LoggerManager) RemoveLogger(instanceId string) {
	lm.mu.Lock()
	logger := lm.loggers[instanceId]
	delete(lm.loggers, instanceId)
	if lm.removed == nil {
		lm.removed = make(map[string]struct{})
	}
	lm.removed[instanceId] = struct{}{}
	lm.mu.Unlock()
	if logger != nil {
		_ = logger.Close()
	}
}

// Flush drains the instance's pending log lines, if a logger exists for it. It
// is used by the log viewer so it reads a file that includes everything written
// up to the request, rather than racing the writer goroutine.
func (lm *LoggerManager) Flush(instanceId string) {
	lm.mu.RLock()
	logger := lm.loggers[instanceId]
	lm.mu.RUnlock()
	if logger != nil {
		logger.Flush()
	}
}

// safeLogID reports whether id is usable as a single directory name. It allows
// internal labels but not separators or dot segments, so filepath.Join cannot
// leave LogDirectory.
func safeLogID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	return !strings.ContainsAny(id, `/\`)
}

func newLogger(instanceId string, config *config.Config) *Logger {
	// Garante que o diretório existe
	logPath := filepath.Join(config.LogDirectory, instanceId)
	// Belt and braces: even if a caller bypassed GetLogger, the directory must
	// remain an immediate child of the configured root.
	if filepath.Dir(filepath.Clean(logPath)) != filepath.Clean(config.LogDirectory) {
		return discardLogger
	}
	_ = os.MkdirAll(logPath, 0755) // Opening the file below reports any failure.

	logFile := filepath.Join(logPath, "instance.log")

	writer := &lumberjack.Logger{
		Filename:   logFile,
		MaxSize:    config.LogMaxSize,
		MaxBackups: config.LogMaxBackups,
		MaxAge:     config.LogMaxAge,
		Compress:   config.LogCompress,
	}

	logger := &Logger{
		config:     config,
		instanceId: instanceId,
		writer:     writer,
		queue:      make(chan []byte, logQueueSize),
		flush:      make(chan chan struct{}),
		done:       make(chan struct{}),
		minLevel:   levelRank(config.LogLevel),
	}

	logger.wg.Add(1)
	go logger.run()
	return logger
}

func (l *Logger) LogInfo(format string, args ...interface{}) {
	l.log("INFO", format, args...)
}

// LogError writes to the instance file and still surfaces on the process log
// (stdout/stderr), so failures stay visible in `docker logs`. Info/debug lines
// are file-only: forwarding every one of them to the process-wide logger was
// the duplicate sink that made the hot path expensive.
func (l *Logger) LogError(format string, args ...interface{}) {
	l.log("ERROR", format, args...)
	applog.Logger.LogError(format, args...)
}

// LogWarn also reaches the process log, unless LOG_LEVEL=ERROR filters it.
func (l *Logger) LogWarn(format string, args ...interface{}) {
	if l != nil && !l.Enabled("WARN") {
		return
	}
	l.log("WARN", format, args...)
	applog.Logger.LogWarn(format, args...)
}

func (l *Logger) LogDebug(format string, args ...interface{}) {
	l.log("DEBUG", format, args...)
}

// log formats, encodes and enqueues one line. The expensive parts (formatting
// and JSON encoding) run outside any lock; the queue send is non-blocking with
// a direct-write fallback, so logging never waits on a full buffer.
func (l *Logger) log(level string, format string, args ...interface{}) {
	if l == nil || l.discard || levelRank(level) < l.minLevel {
		return
	}
	entry := LogEntry{
		Timestamp:  time.Now(),
		Level:      level,
		InstanceId: l.instanceId,
		Message:    fmt.Sprintf(format, args...),
	}

	line, err := json.Marshal(entry)
	if err != nil {
		applog.Logger.LogError("Failed to marshal log entry: %v", err)
		return
	}
	line = append(line, '\n')

	if l.closed.Load() {
		l.writeDirect(line)
		return
	}

	select {
	case l.queue <- line:
	default:
		// The writer is behind: write this line inline rather than dropping it.
		l.writeDirect(line)
	}
}

func (l *Logger) writeDirect(line []byte) {
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	if _, err := l.writer.Write(line); err != nil {
		applog.Logger.LogError("Failed to write log: %v", err)
	}
}

// run is the per-logger writer goroutine. It coalesces queued lines into a
// single Write when possible and drains fully on flush or close.
func (l *Logger) run() {
	defer l.wg.Done()

	buf := make([]byte, 0, initialBatchBytes)

	flush := func() {
		if len(buf) == 0 {
			return
		}
		l.writeMu.Lock()
		_, err := l.writer.Write(buf)
		l.writeMu.Unlock()
		if err != nil {
			applog.Logger.LogError("Failed to write log: %v", err)
		}
		buf = buf[:0]
	}

	drain := func() {
		for {
			select {
			case line := <-l.queue:
				buf = append(buf, line...)
				if len(buf) >= maxBatchBytes {
					flush()
				}
			default:
				flush()
				return
			}
		}
	}

	for {
		select {
		case line := <-l.queue:
			buf = append(buf, line...)
			// Write now if the batch is full, or if nothing else is waiting —
			// the latter keeps a low-traffic logger near-real-time.
			if len(buf) >= maxBatchBytes || len(l.queue) == 0 {
				flush()
			}
		case ack := <-l.flush:
			drain()
			close(ack)
		case <-l.done:
			drain()
			return
		}
	}
}

// Flush blocks until every line queued before the call has been written.
func (l *Logger) Flush() {
	if l == nil || l.discard || l.closed.Load() {
		return
	}
	ack := make(chan struct{})
	select {
	case l.flush <- ack:
		<-ack
	case <-l.done:
	}
}

// Close flushes pending lines and closes the underlying writer. It is safe to
// call more than once.
func (l *Logger) Close() error {
	if l == nil || l.discard {
		return nil
	}
	var err error
	l.closeOnce.Do(func() {
		l.closed.Store(true)
		close(l.done)
		l.wg.Wait()
		l.writeMu.Lock()
		err = l.writer.Close()
		l.writeMu.Unlock()
	})
	return err
}

// GetLogs retorna os logs da instância com filtros opcionais
func (l *Logger) GetLogs(startDate, endDate time.Time, level string, limit int) ([]LogEntry, error) {
	// Implementação movida para o service
	return nil, fmt.Errorf("método movido para instance_service")
}
