package db

import (
	"context"
	"errors"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The pinned GORM release has no ParameterizedQueries setting. Its
// default logger interpolates password hashes, OIDC nonce/verifier
// values and other private fields into slow-query and error logs.
// Keep diagnostics without materializing the SQL or arbitrary error text.
type safeSQLLogger struct {
	logger.Interface
	out   *log.Logger
	level logger.LogLevel
}

func newSafeSQLLogger(out *log.Logger) logger.Interface {
	return &safeSQLLogger{Interface: logger.Discard, out: out, level: logger.Warn}
}

func (l *safeSQLLogger) LogMode(level logger.LogLevel) logger.Interface {
	copy := *l
	copy.level = level
	return &copy
}

func (l *safeSQLLogger) Trace(_ context.Context, begin time.Time, _ func() (string, int64), err error) {
	elapsed := time.Since(begin)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && l.level >= logger.Error {
		l.out.Printf("database operation failed (%T) after %s", err, elapsed.Round(time.Millisecond))
	} else if l.level >= logger.Warn && elapsed >= 200*time.Millisecond {
		l.out.Printf("slow database operation: %s", elapsed.Round(time.Millisecond))
	} else if l.level >= logger.Info {
		l.out.Printf("database operation: %s", elapsed.Round(time.Millisecond))
	}
}
