package main

import (
	"flag"
	"fmt"
	"os"

	"ezhilan/internal/core"
	"ezhilan/internal/dashboard"
	"ezhilan/internal/setup"
	"ezhilan/internal/tui"
)

func main() {
	cmd := flag.String("cmd", "run", "command: run | init | version | resume | dashboard")
	sessionID := flag.String("session", "", "session id to resume (used with resume)")
	dashboardAddr := flag.String("dashboard-addr", "127.0.0.1:8765", "dashboard server listen address")
	flag.Parse()

	switch *cmd {
	case "version":
		fmt.Println("Ezhilan v0.2.0")
	case "init":
		if err := core.InitProject(); err != nil {
			fmt.Fprintf(os.Stderr, "init failed: %v\n", err)
			os.Exit(1)
		}
	case "run":
		p, err := core.NewDefaultProvider()
		if err != nil {
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			os.Exit(1)
		}
		if err := tui.Run(p, ""); err != nil {
			fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
			os.Exit(1)
		}
	case "resume":
		if *sessionID == "" {
			fmt.Fprintf(os.Stderr, "resume requires --session <id>\n")
			os.Exit(2)
		}
		p, err := core.NewDefaultProvider()
		if err != nil {
			fmt.Fprintf(os.Stderr, "resume failed: %v\n", err)
			os.Exit(1)
		}
		if err := tui.Run(p, *sessionID); err != nil {
			fmt.Fprintf(os.Stderr, "resume failed: %v\n", err)
			os.Exit(1)
		}
	case "dashboard":
		srv := dashboard.NewServer()
		go srv.Hub().Run()
		if err := srv.Start(*dashboardAddr); err != nil {
			fmt.Fprintf(os.Stderr, "dashboard failed: %v\n", err)
			os.Exit(1)
		}
	case "setup":
		if err := setup.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "setup failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", *cmd)
		os.Exit(2)
	}
}
