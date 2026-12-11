// Command xray-protect-desktop is the desktop application (system tray)
// that runs the Xray-protect core and web panel locally and opens the
// management UI in the default browser.
//
// Built for Windows with -ldflags "-H windowsgui" so no console appears.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/getlantern/systray"
	"github.com/xray-protect/xray-protect/panel/desktop/version"
	"github.com/xray-protect/xray-protect/panel/internal/api"
	"github.com/xray-protect/xray-protect/panel/internal/corex"
	"github.com/xray-protect/xray-protect/panel/internal/store"
)

//go:embed icon.ico
var trayIcon []byte

var (
	srv      *http.Server
	core     *corex.Core
	panelURL string
	dataDir  string
)

func main() {
	listen := flag.String("listen", "127.0.0.1:2096", "адрес веб-панели")
	dir := flag.String("dir", defaultDataDir(), "каталог данных")
	noBrowser := flag.Bool("no-browser", false, "не открывать браузер при запуске")
	noCore := flag.Bool("no-core", false, "не запускать ядро автоматически")
	flag.Parse()

	dataDir = *dir
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		fatalLog("создание каталога данных: %v", err)
	}
	// файловый лог (окно консоли нет)
	lf, err := os.OpenFile(filepath.Join(dataDir, "desktop.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(lf)
	}

	st, err := store.Open(dataDir)
	if err != nil {
		fatalLog("данные панели: %v", err)
	}
	ring := corex.NewLogRing(2000)
	core = corex.New(st, ring)

	// перенаправляем stdout ядра в лог-файл (окна консоли нет)
	if pr, pw, err := os.Pipe(); err == nil {
		os.Stdout, os.Stderr = pw, pw
		go pump(pr, lf, ring)
	}

	settings := st.Get()
	if settings.AutostartCore && !*noCore {
		go func() {
			if err := core.StartFromDisk(); err != nil {
				ring.Add("[desktop] автозапуск ядра не удался: " + err.Error())
			}
		}()
	}

	srv = &http.Server{
		Addr:              *listen,
		Handler:           api.New(st, core, ring).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	panelURL = "http://" + displayAddr(*listen)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("панель не запустилась: %v", err)
		}
	}()

	if !*noBrowser {
		go func() {
			time.Sleep(600 * time.Millisecond)
			openBrowser(panelURL)
		}()
	}

	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetIcon(trayIcon)
	systray.SetTitle("Xray-protect")
	systray.SetTooltip("Xray-protect — панель управления (" + version.String() + ")")

	mOpen := systray.AddMenuItem("Открыть панель", "Открыть веб-интерфейс в браузере")
	mCore := systray.AddMenuItem("Стоп ядра", "Остановить/запустить ядро")
	mRestart := systray.AddMenuItem("Перезапустить ядро", "Применить конфигурацию заново")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Выход", "Остановить панель и ядро")

	go func() {
		for {
			select {
			case <-mOpen.ClickedCh:
				openBrowser(panelURL)
			case <-mCore.ClickedCh:
				if core.Status().Running {
					core.Stop()
					mCore.SetTitle("Запустить ядро")
				} else {
					if err := core.StartFromDisk(); err != nil {
						log.Printf("старт ядра: %v", err)
					} else {
						mCore.SetTitle("Стоп ядра")
					}
				}
			case <-mRestart.ClickedCh:
				core.Stop()
				if err := core.StartFromDisk(); err != nil {
					log.Printf("рестарт ядра: %v", err)
				} else {
					mCore.SetTitle("Стоп ядра")
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	if srv != nil {
		srv.Close()
	}
	if core != nil {
		core.Stop()
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("не удалось открыть браузер: %v", err)
	}
}

func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if base, err := os.UserConfigDir(); err == nil {
			return filepath.Join(base, "xray-protect")
		}
		return `C:\xray-protect`
	}
	return "./data"
}

func displayAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func pump(r *os.File, lf *os.File, ring *corex.LogRing) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			line := string(buf[:n])
			ring.Add(trimNewline(line))
			if lf != nil {
				lf.WriteString(line)
			}
		}
		if err != nil {
			return
		}
	}
}

func trimNewline(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func fatalLog(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Println(msg)
	// без консоли показать нечего — продолжаем падением
	panic(msg)
}
