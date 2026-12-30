package main

import (
	"log"
	"os"
	"slices"

	"app.missu/core/pkg/engine"
	"app.missu/desktop/internal/platform"
	"app.missu/desktop/internal/selftest"
	"app.missu/desktop/internal/theme"
	"app.missu/desktop/internal/uiapp"
	"app.missu/desktop/internal/webviewhost"
	"app.missu/desktop/resources"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/egoist/mygo/ui"
)

func main() {
	if slices.Contains(os.Args[1:], "--self-test") {
		os.Exit(selftest.Run())
	}

	mygo.App.SetName("Missu")

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	paths := platform.Resolve()
	if err := paths.EnsureDirs(); err != nil {
		log.Println("ensure dirs warning:", err)
	}

	litCorePath, _ := paths.LiteratureCoreDBPath()
	litPackPath, _ := paths.ResolveAsset("literature-pack.json")
	articlesPath, _ := paths.ArticlesJSONPath()
	ecdictPath, _ := paths.ResolveAsset("ecdict.db")

	var appRef *uiapp.App
	challengeHost := webviewhost.NewChallengeHost(webviewhost.ChallengeConfig{
		ParentWindow: func() *mygo.Window {
			if appRef != nil {
				return appRef.Window()
			}
			return nil
		},
		IsDarkTheme: func() bool {
			if appRef != nil {
				return appRef.IsDarkTheme()
			}
			return false
		},
		WindowTitleFunc: func() string {
			if appRef != nil {
				return appRef.ChallengeWindowTitle()
			}
			return "Missu"
		},
	})

	eng, err := engine.New(engine.Options{
		DataDir:                paths.DataDir(),
		LiteratureCoreDBPath:   litCorePath,
		LiteraturePackJSONPath: litPackPath,
		ArticlesJSONPath:       articlesPath,
		ECDICTDBPath:           ecdictPath,
		UserAgent:              webviewhost.DefaultDesktopUserAgent,
		ChallengeHandler:       challengeHost,
		Credentials:            platform.NewCredentialsProvider(paths),
	})
	if err != nil {
		log.Fatal("engine init failed:", err)
	}
	if err := eng.Start(); err != nil {
		_ = eng.Close()
		log.Fatal("engine start failed:", err)
	}

	if st, err := eng.Store.GetSettings(); err == nil {
		mygo.Theme.SetSource(theme.ToMyGoThemeSource(theme.ParseThemeMode(st.ThemeMode)))
	}

	app := uiapp.New(eng, paths, resources.IconPNG)
	appRef = app

	mygo.App.OnSecondInstance(func([]string, string) {
		app.ShowAndFocus()
	})
	mygo.App.OnWindowAllClosed(func() {
		mygo.App.Quit()
	})
	mygo.App.OnQuit(func() {
		app.Shutdown()
	})

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "Missu",
			Width:          1280,
			Height:         840,
			MinWidth:       800,
			MinHeight:      600,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 44,
			Vibrancy:       mygo.VibrancyMica,
			StateKey:       "missu-main-v1",
			Content:        ui.View(app.View),
		})
		app.AttachWindow(win)
	})

	if err := mygo.App.Run(); err != nil {
		app.Shutdown()
		log.Fatal(err)
	}
}
