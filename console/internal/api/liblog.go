package api

import (
	"context"
	"log"
	"log/slog"
	"runtime"
	"strings"
)

// The OpenID library logs through slog's default logger whatever it's given: every refused sign-in writes the app's
// whole request, its redirect and state among it, to the journal, which a support file carries, and its option to switch
// that off does nothing (privacy audit, gap 81). libraryLog keeps only the kind of each of its errors, as "oidc: <what>
// kind=<kind>"; everything else goes on as it is.
type libraryLog struct {
	next  slog.Handler
	attrs []slog.Attr
	group string
}

func (h libraryLog) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h libraryLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return h
}

func (h libraryLog) WithGroup(name string) slog.Handler {
	h.group = name
	return h
}

func (h libraryLog) Handle(ctx context.Context, r slog.Record) error {
	if fromLibrary(r.PC) {
		kept := slog.NewRecord(r.Time, r.Level, "oidc: "+r.Message, r.PC)
		r.Attrs(func(a slog.Attr) bool {
			if kind := errorKind(a); kind != "" {
				kept.AddAttrs(slog.String("kind", kind))
			}
			return true
		})
		return h.next.Handle(ctx, kept)
	}
	next := h.next
	if len(h.attrs) > 0 {
		next = next.WithAttrs(h.attrs)
	}
	if h.group != "" {
		next = next.WithGroup(h.group)
	}
	return next.Handle(ctx, r)
}

// fromLibrary says whether a record was written by the OpenID library.
func fromLibrary(pc uintptr) bool {
	if pc == 0 {
		return false
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	return strings.HasPrefix(frame.Function, "github.com/zitadel/")
}

// errorKind is an OpenID error's kind, such as invalid_request, from the library's attributes, or "".
func errorKind(a slog.Attr) string {
	v := a.Value.Resolve()
	switch {
	case a.Key == "oidc_error" && v.Kind() == slog.KindGroup:
		for _, g := range v.Group() {
			if g.Key == "type" {
				return g.Value.Resolve().String()
			}
		}
	case a.Key == "oidc_error.type":
		return v.String()
	}
	return ""
}

// QuietLibraryLog makes slog's default logger keep the OpenID library's errors to their kind, leaving the log
// package's own output as it was.
func QuietLibraryLog() {
	out, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	slog.SetDefault(slog.New(libraryLog{next: slog.NewTextHandler(out, nil)}))
	log.SetOutput(out)
	log.SetFlags(flags)
	log.SetPrefix(prefix)
}
