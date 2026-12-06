// Package cmd implements the command line interface for ktunnel
package cmd

import (
	"os"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

// version is the ktunnel version. GoReleaser and the container build override
// it via -ldflags "-X github.com/omrikiei/ktunnel/cmd.version=...", so that
// the binary, the image tag and the default --server-image tag stay aligned.
// The literal here is only used for local builds.
var version = "2.6.0"

var port int
var tls bool

// Insecure turns off both halves of v2.4: no generated credentials, no
// encryption and no authentication between the cluster and this machine.
var Insecure bool
var verbose bool

var rootCmd = &cobra.Command{
	Use:     "ktunnel",
	Short:   "Ktunnel is a network tunneling tool for kubernetes",
	Long:    `Built to ease development on kubernetes clusters and allow connectivity between dev machines and clusters`,
	Version: version,
	Args:    cobra.MinimumNArgs(1),
}

var logger = log.Logger{
	Out: os.Stdout,
	Formatter: &log.TextFormatter{
		ForceColors:     true,
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05.000",
	},
	Level: log.InfoLevel,
}

func Execute() {
	// After every init() in the package has run, so that it can name flags
	// and subcommands the other files registered. An init() here could not:
	// Go runs them in filename order, and completion.go sorts before
	// expose.go and inject.go.
	registerCompletions()

	if genDoc := os.Getenv("GEN_DOC"); genDoc == "true" {
		// Cobra adds `completion` on its way into Execute, which is after
		// this; without the call the generated docs are the only place
		// ktunnel's commands are listed and the one that prints the
		// per-shell script is missing from it.
		rootCmd.InitDefaultCompletionCmd()
		err := doc.GenMarkdownTree(rootCmd, "./docs")
		if err != nil {
			log.Errorf("Failed generating docs: %v", err)
		}
	}

	if err := rootCmd.Execute(); err != nil {
		logger.WithError(err).Errorf("error executing command")
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().IntVarP(&port, "port", "p", 28688, "The port to use to establish the tunnel")
	rootCmd.PersistentFlags().BoolVarP(&tls, "tls", "t", false, "Connection uses tls if true, else plain TCP")
	rootCmd.PersistentFlags().BoolVar(&Insecure, "insecure", false,
		"Run the tunnel with no encryption and no authentication (pre-v2.4 behaviour)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose mode")
	_ = rootCmd.MarkFlagRequired("port")
}
