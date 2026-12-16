package flog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/aidenfine/flog/pkg"
)

type Logger struct {
	production bool
	// onPanic    bool
	// onFatal    bool
	name      string
	config    Config
	clock     pkg.Clock
	output    io.Writer
	files     []*os.File
	mu        sync.Mutex
	fields    []pkg.Field
	writer    pkg.ConsoleWriter
	entry     pkg.Entity
	timestamp time.Time
	closed    bool

	caller bool
}

// Config defines configuration options to logger
type Config struct {
	// Level at which logs will show.
	//
	// Options are "PANIC", "FATAL", "ERROR", "DEBUG", "INFO" and "WARN".
	//
	// For example using log level "FATAL" will show any log level "FATAL" and higher.
	LogLevel string

	// List of filepaths where logs will be stored.
	//
	// Leaving this blank will not output any log files.
	OutputPath []string

	// errorOutputPath []string
	// stacktrace bool

	// ShowTime allows you to hide or show the time at which a log was created.
	ShowTime bool

	// Go time layout; empty defaults to time.RFC3339. Used when ShowTime is true.
	TimeEncoding string
}

// New creates a logger and opens its output files in append mode.
//
// production: bool that sets logger in production mode (currently does nothing)
//
// name: loggers can be named, can be useful when you need to quickly see where a log came from (example: user service logger could be named "Users")
//
// cfg: config which the logger will be assigned.
func New(production bool, name string, cfg Config) (*Logger, error) {

	l := &Logger{
		production: production,
		name:       name,
		config:     cfg,
		clock:      pkg.SystemClock,
	}
	outputs := []io.Writer{os.Stderr}
	for _, path := range cfg.OutputPath {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("open log file %q: %w", path, err), l.Close())
		}
		l.files = append(l.files, file)
		outputs = append(outputs, file)
	}
	l.output = io.MultiWriter(outputs...)
	return l, nil
}

func (l *Logger) Info(msg string, fields ...any) {
	l.log("INFO", msg, fields...)
}

func (l *Logger) Debug(msg string, fields ...any) {
	l.log("DEBUG", msg, fields...)
}

func (l *Logger) Error(msg string, fields ...any) {
	l.log("ERROR", msg, fields...)
}

func (l *Logger) Warn(msg string, fields ...any) {
	l.log("WARN", msg, fields...)
}

func (l *Logger) Fatal(msg string, fields ...any) {
	l.log("FATAL", msg, fields...)
}

func (l *Logger) Panic(msg string, fields ...any) {
	l.log("PANIC", msg, fields...)
}

func (l *Logger) log(level, msg string, fields ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return
	}

	caller := ""
	if l.caller {
		_, file, line, ok := runtime.Caller(2)
		if ok {
			caller = fmt.Sprintf(" - %s:%d", filepath.Base(file), line)
		}
	}
	if e := l.check(msg, level, fields...); e != nil {
		_, err := l.writer.WriteLog(l.output, e, caller)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to write log: %v\n", err)
		}
	}
	// clear fields
	clear(l.fields)
	l.fields = l.fields[:0]
	l.entry = pkg.Entity{}

	// is this the best way to do this?
	if level == "PANIC" {
		panic("")
	}
	// once again could this be done differently?
	if level == "FATAL" {
		os.Exit(1)
	}
}

func (l *Logger) Caller() *Logger {
	l.caller = true
	return l
}

// Close releases the output files opened by New. It is safe to call repeatedly.
// Log calls after Close are ignored. Standard error is never closed.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.closed {
		return nil
	}
	l.closed = true
	var errs []error
	for _, file := range l.files {
		if err := file.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (l *Logger) check(msg string, level string, fields ...any) *pkg.Entity {
	if pkg.LogLevelToInt[level] < pkg.LogLevelToInt[l.config.LogLevel] {
		return nil
	}

	var t *time.Time = nil
	if l.config.ShowTime {
		l.timestamp = l.clock.Now()
		t = &l.timestamp
	}

	l.fields = pkg.AppendFields(l.fields[:0], fields...)
	l.entry = pkg.Entity{
		Msg:        msg,
		LoggerName: l.name,
		Time:       t,
		TimeFormat: l.config.TimeEncoding,
		Fields:     l.fields,
		LogLevel:   level,
	}

	// not sure how much this will log.
	// May need to do an offset capture??
	// if l.config.stacktrace {
	// 	stack := debug.Stack()
	// 	fmt.Println(string(stack))
	// }

	return &l.entry

}
