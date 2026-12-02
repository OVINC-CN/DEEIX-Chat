package cli

import (
	"flag"
	"os"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/app"
)

// Run starts the API server with the deployment configuration.
func Run() error {
	flags := flag.NewFlagSet("deeix-chat", flag.ContinueOnError)
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	instance, err := app.NewApp()
	if err != nil {
		return err
	}
	defer instance.Close()
	return instance.Run()
}
