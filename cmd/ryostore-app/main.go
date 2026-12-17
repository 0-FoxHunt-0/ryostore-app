package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/ui"
	"github.com/Ryoku-dev/ryostore-app/internal/updater"
)

var version = "development"
var revision = "development"
var updateMode = "native"
var updateBranch = "main"

func main() {
	showVersion := flag.Bool("version", false, "print the Ryostore version")
	showRevision := flag.Bool("revision", false, "print the source revision")
	verifyUpdate := flag.Bool("verify-update", false, "verify the packaged update and print its revision")
	checkUpdates := flag.Bool("check-updates", false, "prepare the newest tested Ryostore update")
	flag.Parse()
	if *showVersion {
		fmt.Println("Ryostore " + version)
		return
	}
	if *verifyUpdate {
		if _, err := desktopcatalog.ContentRoot(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		helper := os.Getenv("RYOSTORE_CONTENT_HELPER")
		if helper == "" {
			exe, err := os.Executable()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			helper = filepath.Join(filepath.Dir(exe), "ryostore-content")
		}
		if info, err := os.Stat(helper); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			fmt.Fprintln(os.Stderr, "Missing content installer")
			os.Exit(1)
		}
		fmt.Println(revision)
		return
	}
	if *showRevision {
		fmt.Println(revision)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	update := updater.Init(ctx, revision, updateMode, updateBranch)
	if *checkUpdates {
		if err := updater.CheckNow(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(updater.Message())
		return
	}
	if update.Launch(os.Args[1:]) {
		return
	}
	updater.Start()
	if err := ui.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
