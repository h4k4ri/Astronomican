package logger

import (
	"fmt"
	"log"
	"os"
	"time"
)

type Logger struct {
	info  *log.Logger
	warn  *log.Logger
	error *log.Logger
	debug *log.Logger
}

func New() *Logger {
	return &Logger{
		info:  log.New(os.Stdout, "[INFO] ", log.Ldate|log.Ltime),
		warn:  log.New(os.Stdout, "[WARN] ", log.Ldate|log.Ltime),
		error: log.New(os.Stderr, "[ERROR] ", log.Ldate|log.Ltime|log.Lshortfile),
		debug: log.New(os.Stdout, "[DEBUG] ", log.Ldate|log.Ltime),
	}
}

func (l *Logger) Info(format string, args ...interface{}) {
	l.info.Printf(format, args...)
}

func (l *Logger) Warn(format string, args ...interface{}) {
	l.warn.Printf(format, args...)
}

func (l *Logger) Error(format string, args ...interface{}) {
	l.error.Printf(format, args...)
}

func (l *Logger) Debug(format string, args ...interface{}) {
	l.debug.Printf(format, args...)
}

func (l *Logger) Request(method, path string, statusCode int, duration time.Duration) {
	l.info.Printf("%s %s %d %v", method, path, statusCode, duration)
}

func (l *Logger) Fatal(format string, args ...interface{}) {
	l.error.Fatalf(format, args...)
	os.Exit(1)
}

func (l *Logger) RequestWithError(method, path string, err error) {
	l.error.Printf("%s %s error: %v", method, path, err)
}

func Default() *Logger {
	return New()
}

func Info(format string, args ...interface{}) {
	log.Printf("[INFO] "+format, args...)
}

func Warn(format string, args ...interface{}) {
	log.Printf("[WARN] "+format, args...)
}

func Error(format string, args ...interface{}) {
	log.Printf("[ERROR] "+format, args...)
}

func Fatal(format string, args ...interface{}) {
	log.Fatalf("[FATAL] "+format, args...)
}

func Debug(format string, args ...interface{}) {
	log.Printf("[DEBUG] "+format, args...)
}

func Request(method, path string, statusCode int, duration time.Duration) {
	log.Printf("[INFO] %s %s %d %v", method, path, statusCode, duration)
}

func RequestWithError(method, path string, err error) {
	log.Printf("[ERROR] %s %s error: %v", method, path, err)
}

func LogOperation(operation string, err error) {
	if err != nil {
		Error("%s failed: %v", operation, err)
	} else {
		Info("%s completed successfully", operation)
	}
}

func LogOperationWithResult(operation string, result string) {
	Info("%s: %s", operation, result)
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%.2fm", d.Minutes())
}
