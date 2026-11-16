package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/corani/gactus/internal/mirage"
)

//go:generate go run ./internal/bootstrap

//go:embed licenses/*.txt
var licenses embed.FS

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gactus:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("gactus", flag.ContinueOnError)
	flags.SetOutput(stderr)
	version := flags.Bool("version", false, "print model and runtime versions")
	showLicenses := flags.Bool("licenses", false, "print bundled third-party licenses")
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: gactus [flags] COMMAND [args]\n\nCommands:\n  mirage    Describe an image as JSON\n\nUse gactus mirage -help for image-description options.\n\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showLicenses {
		entries, err := licenses.ReadDir("licenses")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			data, err := licenses.ReadFile("licenses/" + entry.Name())
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintf(stdout, "%s\n\n%s\n", entry.Name(), data); err != nil {
				return err
			}
		}
		return nil
	}
	if *version {
		_, err := fmt.Fprintln(stdout, "gactus (Cactus 4.0.0 WASM/wazero; Mirage "+mirage.Revision+")")
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("expected a command; use gactus -help for usage")
	}
	switch flags.Arg(0) {
	case "mirage":
		if err := runMirage(flags.Args()[1:], stdin, stdout, stderr); err != nil {
			return fmt.Errorf("mirage: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unknown command %q; use gactus -help for usage", flags.Arg(0))
	}
}
