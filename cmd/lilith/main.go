package main

import (
	"context"
	"d2rm.local/lilith/internal/clientexit"
	"d2rm.local/lilith/internal/eventjournal"
	"d2rm.local/lilith/internal/history"
	"fmt"
	"log"
	"log/slog"
	"math/rand"
	_ "net/http/pprof"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	sloggger "d2rm.local/lilith/cmd/lilith/log"
	"d2rm.local/lilith/internal/bot"
	"d2rm.local/lilith/internal/config"
	"d2rm.local/lilith/internal/event"
	"d2rm.local/lilith/internal/remote/discord"
	"d2rm.local/lilith/internal/remote/droplog"
	ngrokremote "d2rm.local/lilith/internal/remote/ngrok"
	"d2rm.local/lilith/internal/remote/telegram"
	"d2rm.local/lilith/internal/server"
	"d2rm.local/lilith/internal/utils"
	"d2rm.local/lilith/internal/utils/winproc"
	"github.com/inkeliz/gowebview"
	"golang.org/x/sync/errgroup"
)

var (
	buildID   string
	buildTime string
)

// windowTitles is a pool of plausible-looking application names used to
// rotate the Lilith window title at runtime, reducing its visibility.
var windowTitles = []string{
	"Microsoft Visual Studio Code",
	"Windows PowerShell",
	"File Explorer",
	"Notepad",
	"Calculator",
	"Resource Monitor",
	"System Information",
	"Microsoft Edge",
	"Task Scheduler",
	"Performance Monitor",
	"Event Viewer",
	"Device Manager",
	"Disk Management",
	"Services",
	"Registry Editor",
	"Command Prompt",
	"Windows Security",
	"Settings",
	"Control Panel",
	"Paint",
}

// wrapWithRecover wraps a function with panic recovery logic
func wrapWithRecover(logger *slog.Logger, f func() error) func() error {
	return func() error {
		defer func() {
			if r := recover(); r != nil {
				stackTrace := debug.Stack()
				errMsg := fmt.Sprintf("panic recovered: %v\nStacktrace: %s", r, stackTrace)
				logger.Error(errMsg)
				sloggger.FlushLog()
			}
		}()
		return f()
	}
}

func main() {

	_ = buildID
	_ = buildTime

	err := config.Load()
	if err != nil {
		utils.ShowDialog("Error loading configuration", err.Error())
		log.Fatalf("Error loading configuration: %s", err.Error())
		return
	}

	// Ensure a sensible default delay for Auto Start if not configured
	if config.Lilith.AutoStart.DelaySeconds <= 0 {
		config.Lilith.AutoStart.DelaySeconds = 60
	}

	logger, err := sloggger.NewLogger(config.Lilith.Debug.Log, config.Lilith.LogSaveDirectory, "")
	if err != nil {
		log.Fatalf("Error starting logger: %s", err.Error())
	}
	defer sloggger.FlushAndClose()

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("fatal error detected, Lilith will close with the following error: %v\n Stacktrace: %s", r, debug.Stack())
			logger.Error(err.Error())
			sloggger.FlushAndClose()
			utils.ShowDialog("Lilith error :(", fmt.Sprintf("Lilith will close due to an expected error, please check the latest log file for more info!\n %s", err.Error()))
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	g, ctx := errgroup.WithContext(ctx)

	winproc.SetProcessDpiAware.Call() // Set DPI awareness to be able to read the correct scale and show the window correctly

	eventListener := event.NewListener(logger)

	// Centralized droplog writer registration
	dropBase := config.Lilith.LogSaveDirectory
	if dropBase == "" {
		dropBase = "logs"
	}
	dropDir := filepath.Join(dropBase, "droplogs")
	dropWriter := droplog.NewWriter(dropDir, logger)
	eventListener.Register(dropWriter.Handle)

	// Event journal (logs/Events-<date>.txt + last problem per character).
	clientexit.SetDir(dropBase)
	journal := eventjournal.New(dropBase)
	eventjournal.SetDefault(journal)
	eventListener.Register(journal.Handle)

	// Run history (history/runs.sqlite, records/sessions schema).
	if store, herr := history.Open("history"); herr != nil {
		logger.Warn("Run history unavailable", slog.Any("error", herr))
	} else {
		history.SetDefault(store)
		defer store.Close()
	}
	manager := bot.NewSupervisorManager(logger, eventListener)
	scheduler := bot.NewScheduler(manager, logger)
	go scheduler.Start()
	srv, err := server.New(logger, manager, scheduler)
	if err != nil {
		log.Fatalf("Error starting local server: %s", err.Error())
	}
	eventListener.Register(srv.HandleRunewordHistory)
	eventListener.Register(srv.HandleAIEvents)
	var ngrokTunnel *ngrokremote.Tunnel
	if config.Lilith.Ngrok.Enabled {
		if config.Lilith.Ngrok.Authtoken == "" && os.Getenv("NGROK_AUTHTOKEN") == "" {
			logger.Warn("ngrok enabled but no authtoken set; skipping tunnel start")
		} else {
			opts := ngrokremote.Options{
				LocalAddr:     panelURL(),
				Authtoken:     config.Lilith.Ngrok.Authtoken,
				Region:        config.Lilith.Ngrok.Region,
				Domain:        config.Lilith.Ngrok.Domain,
				BasicAuthUser: config.Lilith.Ngrok.BasicAuthUser,
				BasicAuthPass: config.Lilith.Ngrok.BasicAuthPass,
			}
			tunnel, err := ngrokremote.Start(ctx, opts)
			if err != nil {
				logger.Error("ngrok tunnel failed to start", slog.Any("error", err))
			} else {
				logger.Info("ngrok tunnel established", slog.String("url", tunnel.URL()))
				if config.Lilith.Ngrok.SendURL {
					go event.Send(event.NgrokTunnel(tunnel.URL()))
				}
			}
			ngrokTunnel = tunnel
		}
	}

	g.Go(wrapWithRecover(logger, func() error {
		displayScale := config.GetCurrentDisplayScale()

		// 1. Load dimensions from config, or use defaults
		width := config.Lilith.WindowWidth
		if width <= 0 {
			width = 1280
		}
		height := config.Lilith.WindowHeight
		if height <= 0 {
			height = 877
		}

		if os.Getenv("LILITH_HEADLESS") == "1" {
			logger.Info("Running headless; open " + panelURL() + " in a browser")
			<-ctx.Done()
			return nil
		}
		w, err := gowebview.New(&gowebview.Config{URL: panelURL(), WindowConfig: &gowebview.WindowConfig{
			Title: "Lilith",
			Size: &gowebview.Point{
				X: int64(float64(width) * displayScale),
				Y: int64(float64(height) * displayScale),
			},
		}})
		if err != nil {
			if w != nil {
				w.Destroy()
			}
			logger.Warn("Webview could not be started, running headless. Open "+panelURL()+" in a browser", slog.Any("error", err))
			<-ctx.Done()
			return nil
		}

		// 2. Set HintNone to allow mouse resizing
		w.SetSize(&gowebview.Point{
			X: int64(float64(width) * displayScale),
			Y: int64(float64(height) * displayScale),
		}, gowebview.HintNone)

		// 3. Start Auto-Save Polling
		go func() {
			handle := w.Window() // Get native Windows handle
			user32 := syscall.NewLazyDLL("user32.dll")
			getWindowRect := user32.NewProc("GetWindowRect")
			isIconic := user32.NewProc("IsIconic")
			type RECT struct{ Left, Top, Right, Bottom int32 }

			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					// Check if minimized (IsIconic returns non-zero if minimized)
					minimized, _, _ := isIconic.Call(handle)
					if minimized != 0 {
						continue
					}

					var rect RECT
					ret, _, _ := getWindowRect.Call(handle, uintptr(unsafe.Pointer(&rect)))
					if ret != 0 {
						curW := int(float64(rect.Right-rect.Left) / displayScale)
						curH := int(float64(rect.Bottom-rect.Top) / displayScale)

						// Check if size is valid and has changed
						if curW > 100 && curH > 100 {
							if curW != config.Lilith.WindowWidth || curH != config.Lilith.WindowHeight {
								config.Lilith.WindowWidth = curW
								config.Lilith.WindowHeight = curH
								config.ValidateAndSaveConfig(*config.Lilith)
							}
						}
					}
				}
			}
		}()

		// 4. Randomly rotate window title to avoid identification
		go func() {
			handle := w.Window()
			for {
				titlePtr, err := syscall.UTF16PtrFromString(windowTitles[rand.Intn(len(windowTitles))])
				if err == nil {
					winproc.SetWindowText.Call(handle, uintptr(unsafe.Pointer(titlePtr)))
				}
				// Random delay between 20 and 90 seconds
				delay := time.Duration(20+rand.Intn(71)) * time.Second
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}
		}()

		defer w.Destroy()
		w.Run()

		// The panel window is the app: closing it quits Lilith completely, so
		// no bot (or crash-restart watcher) keeps running in the background.
		logger.Info("Panel window closed, shutting down")
		manager.StopAll()
		cancel()
		go func() {
			time.Sleep(5 * time.Second)
			os.Exit(0)
		}()
		return nil
	}))

	// Discord Bot initialization
	if config.Lilith.Discord.Enabled {
		discordBot, err := discord.NewBot(
			config.Lilith.Discord.Token,
			config.Lilith.Discord.ChannelID,
			config.Lilith.Discord.ItemChannelID,
			manager,
			config.Lilith.Discord.UseWebhook,
			config.Lilith.Discord.WebhookURL,
			config.Lilith.Discord.ItemWebhookURL,
		)
		if err != nil {
			logger.Error("Discord could not been initialized", slog.Any("error", err))
			return
		}

		eventListener.Register(discordBot.Handle)
		if !config.Lilith.Discord.UseWebhook {
			g.Go(wrapWithRecover(logger, func() error {
				return discordBot.Start(ctx)
			}))
		}
	}

	// Telegram Bot initialization
	if config.Lilith.Telegram.Enabled {
		telegramBot, err := telegram.NewBot(config.Lilith.Telegram.Token, config.Lilith.Telegram.ChatID, logger)
		if err != nil {
			logger.Error("Telegram could not been initialized", slog.Any("error", err))
			return
		}

		eventListener.Register(telegramBot.Handle)
		g.Go(wrapWithRecover(logger, func() error {
			return telegramBot.Start(ctx)
		}))
	}

	g.Go(wrapWithRecover(logger, func() error {
		defer cancel()
		return srv.Listen(panelPort())
	}))

	g.Go(wrapWithRecover(logger, func() error {
		defer cancel()
		return eventListener.Listen(ctx)
	}))

	g.Go(wrapWithRecover(logger, func() error {
		<-ctx.Done()
		logger.Info("Lilith shutting down...")
		cancel()
		manager.StopAll()
		scheduler.Stop()
		err = srv.Stop()
		if err != nil {
			logger.Error("error stopping local server", slog.Any("error", err))
		}
		if ngrokTunnel != nil {
			if closeErr := ngrokTunnel.Close(); closeErr != nil {
				logger.Error("error stopping ngrok tunnel", slog.Any("error", closeErr))
			}
		}

		return err
	}))

	err = g.Wait()
	if err != nil {
		cancel()
		logger.Error("Error running Lilith", slog.Any("error", err))
		return
	}

	sloggger.FlushAndClose()
}

// panelPort is the dashboard port: 8087, or LILITH_PORT when set (to run next
// to another bot that already uses 8087).
func panelPort() int {
	if p, err := strconv.Atoi(os.Getenv("LILITH_PORT")); err == nil && p > 0 {
		return p
	}
	return 8087
}

func panelURL() string { return fmt.Sprintf("http://localhost:%d", panelPort()) }
