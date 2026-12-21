// Command songs is a song-guessing game for signalbot: /song plays a few
// songs from a Deezer chart, each as a short clip cut at random from its
// 30-second preview, players reply to each clip with its title or artist,
// and when a song's time is up the bot reveals it, with who got it, and
// plays the next.
//
// It is an MCP server on stdio (protocol 2025-06-18, newline-delimited
// JSON-RPC) that speaks signalbot's addon extension: signalbot starts it as
// a child process, calls its tools for /song and for each reply its watch
// takes, and reads its outbox for the songs, reveals and results. It uses
// no model. Stdout carries nothing but the protocol. It keeps its state in SONGS_STATE_DIR and
// sends logs to signalbot; the log never holds a title, an artist,
// an answer, a name or message text.
//
// Every setting is a SONGS_ variable, which signalbot passes to an addon
// server called songs; see README.md.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/robdevops/SongGuess/internal/httpx"
)

func main() { os.Exit(run()) }

func run() int {
	// Stdout is the protocol's: anything else printed by mistake goes to
	// stderr, which signalbot counts but never logs.
	stdout := os.Stdout
	os.Stdout = os.Stderr
	cfg, err := loadConfig(os.Getenv)
	if err == nil {
		err = checkDir(cfg.StateDir)
	}
	if err != nil {
		protocolLog(stdout, "error", fmt.Sprintf("can't start: %v", err))
		return 1
	}
	debug.SetMemoryLimit(cfg.MemLimit)
	s, err := newServer(cfg, realClock{}, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), httpx.Client(4), nil)
	if err != nil {
		protocolLog(stdout, "error", fmt.Sprintf("can't start: %v", err))
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	err = s.srv.Run(ctx, os.Stdin, stdout)
	s.shutdown()
	s.save()
	if err != nil && !errors.Is(err, context.Canceled) {
		protocolLog(stdout, "error", fmt.Sprintf("stopped: %v", err))
		return 1
	}
	protocolLog(stdout, "info", "stopped")
	return 0
}

// protocolLog writes lifecycle diagnostics when the addon wire is not running.
func protocolLog(out io.Writer, level, text string) {
	json.NewEncoder(out).Encode(map[string]any{
		"jsonrpc": "2.0", "method": "notifications/message",
		"params": map[string]string{"level": level, "data": text},
	})
}
