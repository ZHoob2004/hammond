package db

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSafeSQLLoggerNeverExpandsPrivateParameters(t *testing.T) {
	var buf bytes.Buffer
	l := newSafeSQLLogger(log.New(&buf, "", 0))
	sql := func() (string, int64) {
		t.Fatal("logger evaluated credential-bearing SQL")
		return "", 0
	}
	ctx := context.Background()
	l.Trace(ctx, time.Now(), sql, errors.New("private-password-hash"))
	l.Trace(ctx, time.Now().Add(-time.Second), sql, nil)
	l.Trace(ctx, time.Now(), sql, gorm.ErrRecordNotFound)
	l.LogMode(logger.Info).Trace(ctx, time.Now(), sql, nil)
	l.LogMode(logger.Silent).Trace(ctx, time.Now(), sql, errors.New("private-verifier"))
	if strings.Contains(buf.String(), "private-") {
		t.Fatal("private error value logged")
	}
	if !strings.Contains(buf.String(), "database operation failed") || !strings.Contains(buf.String(), "slow database operation") {
		t.Fatal("missing safe SQL diagnostics")
	}
}
