// Command xray-protect-panel is the web management panel for the
// Xray-protect core (embedded in-process).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/xray-protect/xray-protect/panel/internal/api"
	"github.com/xray-protect/xray-protect/panel/internal/corex"
	"github.com/xray-protect/xray-protect/panel/internal/store"
)

func main() {
	listen := flag.String("listen", "", "адрес панели, напр. 0.0.0.0:2096 (по умолчанию — из настроек)")
	dir := flag.String("dir", "data", "каталог данных панели")
	flag.Parse()

	origOut, origErr := os.Stdout, os.Stderr
	ring := corex.NewLogRing(4000)

	// Capture everything the embedded core (and this process) prints.
	if pr, pw, err := os.Pipe(); err == nil {
		os.Stdout, os.Stderr = pw, pw
		go pumpLines(pr, origOut, ring)
	}

	st, err := store.Open(*dir)
	if err != nil {
		fmt.Fprintf(origErr, "ошибка инициализации данных: %v\n", err)
		os.Exit(1)
	}

	core := corex.New(st, ring)
	settings := st.Get()

	fmt.Fprintf(origOut, "Xray-protect panel v%s\n", api.PanelVersion)
	fmt.Fprintf(origOut, "данные: %s\n", absOf(*dir))
	if !st.HasAdmin() {
		fmt.Fprintf(origOut, "первый запуск: откройте панель и задайте пароль администратора\n")
	}
	if settings.AutostartCore {
		go func() {
			if err := core.StartFromDisk(); err != nil {
				ring.Add("[panel] автозапуск ядра не удался: " + err.Error())
			}
		}()
	} else {
		ring.Add("[panel] автозапуск ядра отключён в настройках")
	}

	addr := settings.Listen
	if *listen != "" {
		addr = *listen
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.New(st, core, ring).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		fmt.Fprintf(origOut, "панель: http://%s\n", displayAddr(addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(origErr, "панель не запустилась: %v\n", err)
			os.Exit(1)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Fprintln(origOut, "остановка панели...")
	srv.Close()
	core.Stop()
}

// pumpLines reads captured output line by line: mirrors it to the real
// stdout and stores it in the log ring.
func pumpLines(r *os.File, mirror io.Writer, ring *corex.LogRing) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		ring.Add(line)
		fmt.Fprintln(mirror, line)
	}
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, "0.0.0.0:") || strings.HasPrefix(addr, "[::]:") {
		return strings.Replace(strings.Replace(addr, "0.0.0.0", "localhost", 1), "[::]", "localhost", 1)
	}
	return addr
}

func absOf(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
