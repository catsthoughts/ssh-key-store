// keyctl is a small CLI for querying SSH keys from the ssh-key-store HTTP API.
//
// It uses the public export endpoint (GET /api/v1/contours/:id/keys), so it
// does not need a Keycloak token.
//
// Subcommands:
//
//	contours                          list active contours (name, id)
//	list <contour-name> [flags]       list keys in a contour
//
// Examples:
//
//	keyctl contours
//	keyctl list production
//	keyctl list production -format json
//	keyctl list production -format authorized_keys > authorized_keys
//	keyctl -api http://localhost:8081 list staging
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

const (
	defaultAPI     = "http://localhost:8081"
	defaultTimeout = 10 * time.Second
)

type contour struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type keyEntry struct {
	ID          string    `json:"id"`
	ContourID   string    `json:"contour_id"`
	Username    string    `json:"username"`
	PublicKey   string    `json:"public_key"`
	Name        string    `json:"name,omitempty"`
	Fingerprint string    `json:"fingerprint"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Global flags must come before the subcommand, e.g. `keyctl -api URL list production`.
	global := flag.NewFlagSet("keyctl", flag.ContinueOnError)
	global.SetOutput(os.Stderr)
	apiFlag := global.String("api", envOrDefault("SSH_KEY_STORE_API_URL", defaultAPI),
		"base URL of the ssh-key-store API (env: SSH_KEY_STORE_API_URL)")
	timeoutFlag := global.Duration("timeout", defaultTimeout, "HTTP timeout")
	global.Usage = func() { printUsage(global) }

	if err := global.Parse(args); err != nil {
		return err
	}
	rest := global.Args()
	if len(rest) == 0 {
		printUsage(global)
		return errors.New("missing subcommand")
	}

	client := &http.Client{Timeout: *timeoutFlag}
	base := strings.TrimRight(*apiFlag, "/")

	switch rest[0] {
	case "contours":
		return cmdContours(client, base, rest[1:])
	case "list":
		return cmdList(client, base, rest[1:])
	case "help", "-h", "--help":
		printUsage(global)
		return nil
	default:
		printUsage(global)
		return fmt.Errorf("unknown subcommand %q", rest[0])
	}
}

func cmdContours(client *http.Client, base string, args []string) error {
	fs := flag.NewFlagSet("contours", flag.ContinueOnError)
	format := fs.String("format", "table", "output format: table|json")
	if err := fs.Parse(args); err != nil {
		return err
	}

	contours, err := fetchContours(client, base)
	if err != nil {
		return err
	}

	switch *format {
	case "json":
		return writeJSON(os.Stdout, contours)
	case "table", "":
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tID")
		for _, c := range contours {
			fmt.Fprintf(w, "%s\t%s\n", c.Name, c.ID)
		}
		return w.Flush()
	default:
		return fmt.Errorf("unknown format %q (expected table|json)", *format)
	}
}

func cmdList(client *http.Client, base string, args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	format := fs.String("format", "table", "output format: table|json|authorized_keys")

	// Allow interleaving flags and the positional `contour-name` argument,
	// e.g. both `keyctl list production -format json` and
	// `keyctl list -format json production` work.
	name, flagArgs, err := extractPositional(args)
	if err != nil {
		return err
	}
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if len(fs.Args()) > 0 {
		return fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if name == "" {
		return errors.New("contour name is required, e.g. `keyctl list production`")
	}

	contourID, err := resolveContourID(client, base, name)
	if err != nil {
		return err
	}

	// authorized_keys — fetch raw text directly, server renders it already.
	if *format == "authorized_keys" {
		return fetchAuthorizedKeys(client, base, contourID, os.Stdout)
	}

	keys, err := fetchKeys(client, base, contourID)
	if err != nil {
		return err
	}

	switch *format {
	case "json":
		return writeJSON(os.Stdout, keys)
	case "table", "":
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "USERNAME\tNAME\tFINGERPRINT\tUPLOADED")
		for _, k := range keys {
			display := k.Name
			if display == "" {
				display = "-"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				k.Username, display, k.Fingerprint, k.UploadedAt.UTC().Format(time.RFC3339))
		}
		if err := w.Flush(); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "\n%d key(s) in contour %q\n", len(keys), name)
		return nil
	default:
		return fmt.Errorf("unknown format %q (expected table|json|authorized_keys)", *format)
	}
}

// resolveContourID resolves a contour by its human-readable name to a UUID.
// Matching is case-insensitive. If no contour matches, returns an error listing available ones.
func resolveContourID(client *http.Client, base, name string) (string, error) {
	contours, err := fetchContours(client, base)
	if err != nil {
		return "", err
	}
	want := strings.ToLower(strings.TrimSpace(name))
	var available []string
	for _, c := range contours {
		available = append(available, c.Name)
		if strings.ToLower(c.Name) == want {
			return c.ID, nil
		}
	}
	return "", fmt.Errorf("contour %q not found (available: %s)", name, strings.Join(available, ", "))
}

func fetchContours(client *http.Client, base string) ([]contour, error) {
	var body struct {
		Contours []contour `json:"contours"`
	}
	if err := getJSON(client, base+"/api/v1/contours", &body); err != nil {
		return nil, fmt.Errorf("fetch contours: %w", err)
	}
	return body.Contours, nil
}

func fetchKeys(client *http.Client, base, contourID string) ([]keyEntry, error) {
	var body struct {
		Keys []keyEntry `json:"keys"`
	}
	u := base + "/api/v1/contours/" + url.PathEscape(contourID) + "/keys"
	if err := getJSON(client, u, &body); err != nil {
		return nil, fmt.Errorf("fetch keys: %w", err)
	}
	return body.Keys, nil
}

func fetchAuthorizedKeys(client *http.Client, base, contourID string, out io.Writer) error {
	u := base + "/api/v1/contours/" + url.PathEscape(contourID) + "/keys?format=authorized_keys"
	resp, err := client.Get(u)
	if err != nil {
		return fmt.Errorf("fetch authorized_keys: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch authorized_keys: unexpected status %s", resp.Status)
	}
	_, err = io.Copy(out, resp.Body)
	return err
}

func getJSON(client *http.Client, url string, out interface{}) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("GET %s: %s: %s", url, resp.Status, strings.TrimSpace(string(snippet)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func writeJSON(w io.Writer, v interface{}) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// extractPositional splits args into (positional, flagArgs). It takes the first
// non-flag token as the positional argument. Tokens starting with "-" that take
// a value (either "-k v" or "-k=v") are left together in flagArgs so that
// flag.Parse can consume them correctly.
//
// Returns an error if more than one positional argument is found.
func extractPositional(args []string) (positional string, flagArgs []string, err error) {
	i := 0
	for i < len(args) {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			// If the flag doesn't use "=" and isn't the last token, assume the
			// next token is its value. This is a small, stdlib-flag-friendly
			// heuristic — it's fine because our flags all take values.
			if !strings.Contains(a, "=") && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			i++
			continue
		}
		if positional != "" {
			return "", nil, fmt.Errorf("unexpected extra argument %q (already got %q)", a, positional)
		}
		positional = a
		i++
	}
	return positional, flagArgs, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func printUsage(fs *flag.FlagSet) {
	fmt.Fprintf(fs.Output(), `keyctl — query ssh-key-store over HTTP.

Usage:
  keyctl [global flags] <subcommand> [flags] [args]

Subcommands:
  contours                     List active contours.
  list <contour-name>          List keys in a contour (by name, e.g. production).
  help                         Show this help.

Global flags:
`)
	fs.PrintDefaults()
	fmt.Fprint(fs.Output(), `
Examples:
  keyctl contours
  keyctl list production
  keyctl list production -format json
  keyctl list production -format authorized_keys > authorized_keys
  SSH_KEY_STORE_API_URL=http://ssh-key-store.internal keyctl list staging
`)
}
