package event

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"runtime/debug"
	"time"

	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/utils"
)

var events = make(chan Event)

type Listener struct {
	handlers     []Handler
	DropHandlers map[int]Handler
	logger       *slog.Logger
}

type Handler func(ctx context.Context, e Event) error

func NewListener(logger *slog.Logger) *Listener {
	return &Listener{
		logger:       logger,
		DropHandlers: make(map[int]Handler),
	}
}

func (l *Listener) Register(h Handler) {
	l.handlers = append(l.handlers, h)
}

func (l *Listener) Listen(ctx context.Context) error {
	for {
		select {
		case e := <-events:
			if _, err := os.Stat("screenshots"); os.IsNotExist(err) {
				err = os.MkdirAll("screenshots", os.ModePerm)
				if err != nil {
					l.logger.Error("error creating screenshots directory", slog.Any("error", err))
				}
			}

			if e.Image() != nil && config.Lilith.Debug.Screenshots {
				fileName := fmt.Sprintf("screenshots/error-%s.jpeg", time.Now().Format("2006-01-02 15_04_05"))
				err := utils.SaveImageJPEG(e.Image(), fileName)
				if err != nil {
					l.logger.Error("error saving screenshot", slog.Any("error", err))
				}
			}

			for _, h := range l.handlers {
				if err := l.safeRun(ctx, h, e); err != nil && e.Message() != "" {
					l.logger.Error("error running event handler", slog.Any("error", err))
				}
			}
			for _, h := range l.DropHandlers {
				if err := l.safeRun(ctx, h, e); err != nil {
					l.logger.Error("error running event Drop handler", slog.Any("error", err))
				}
			}

		case <-ctx.Done():
			return nil
		}
	}
}

func (l *Listener) WaitForEvent(ctx context.Context) Event {
	evtChan := make(chan Event)
	idx := rand.Intn(math.MaxInt64)
	l.DropHandlers[idx] = func(ctx context.Context, e Event) error {
		evtChan <- e
		return nil
	}
	// Clean up the handler when we're done
	defer func() {
		delete(l.DropHandlers, idx)
	}()

	for {
		select {
		case e := <-evtChan:
			return e
		case <-ctx.Done():
			return nil
		}
	}
}

func Send(e Event) {
	events <- e
}

// safeRun runs one handler; a panic in a handler (drop log, notifications,
// journal, ...) is logged and must not stop the listener or the app.
func (l *Listener) safeRun(ctx context.Context, h Handler, e Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			l.logger.Error("event handler panicked", slog.Any("panic", r), slog.String("stack", string(debug.Stack())))
			err = nil
		}
	}()
	return h(ctx, e)
}
