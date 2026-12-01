package api

import (
	"strconv"
	"testing/fstest"

	"patai/console/internal/auth"
	"patai/console/internal/store"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func hashOf(secret string) string { return auth.HashSecret(secret) }

// mapFS is a UI of one page, with the front page beside it.
func mapFS(path, content string) fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("<html>")}, path: {Data: []byte(content)}}
}

func auditFilterOf(action string) store.AuditFilter { return store.AuditFilter{Action: action} }
