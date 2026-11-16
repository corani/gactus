package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/corani/gactus/internal/mirage"
)

func runMirage(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("gactus mirage", flag.ContinueOnError)
	flags.SetOutput(stderr)
	pretty := flags.Bool("pretty", false, "indent the JSON output")
	options := flags.String("options", "{}", "Mirage options as a JSON object (sections, fields, conf, mask_format, form)")
	language := flags.String("language", "", "output language (en, de, fr, es, it, nl, pl)")
	keywords := flags.String("keywords", "", "keywords to guide recognition")
	model := flags.String("model", "", "use a local .cact model instead of the embedded Mirage weights")
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: gactus mirage [flags] IMAGE\n\nDescribe a JPEG, PNG, or GIF locally as JSON. Use - for stdin.\nPlace flags after mirage and before IMAGE. Model weights and engine are embedded.\n\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("expected one image path; use gactus mirage -help for usage")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*options), &obj); err != nil || obj == nil {
		return errors.New("-options must be a JSON object")
	}
	if strings.ContainsRune(*language, 0) || strings.ContainsRune(*keywords, 0) {
		return errors.New("language and keywords must not contain NUL characters")
	}
	if *language != "" && !strings.Contains("|en|de|fr|es|it|nl|pl|", "|"+*language+"|") {
		return fmt.Errorf("unsupported language %q (use en, de, fr, es, it, nl, pl)", *language)
	}
	input := stdin
	if path := flags.Arg(0); path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("open image: %w", err)
		}
		defer f.Close()
		input = f
	}
	rgb, width, height, err := readImage(input)
	if err != nil {
		return err
	}
	result, err := mirage.Describe(rgb, width, height, *options, *language, *keywords, *model)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	if *pretty {
		err = json.Indent(&output, result, "", "  ")
	} else {
		err = json.Compact(&output, result)
	}
	if err != nil {
		return fmt.Errorf("invalid JSON from Mirage: %w", err)
	}
	output.WriteByte('\n')
	_, err = stdout.Write(output.Bytes())
	return err
}
