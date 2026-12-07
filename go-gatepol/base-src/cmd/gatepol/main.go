// Command gatepol checks a gateway configuration, explains effective policies and replays access logs.
//
//	gatepol -config gw.conf -check                 # parse + resolve every tenant, list them
//	gatepol -config gw.conf -explain beta:/export   # effective policy of a tenant (and of a path)
//	gatepol -config gw.conf -replay access.log      # decide every logged request, print rejections + summary
//
// Access log lines: RFC3339-time tenant METHOD path [client-address]   (# comments and blank lines are ignored)
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"
	"time"

	"example.com/gatepol/internal/gateway"
)

func main() {
	cfg := flag.String("config", "gw.conf", "configuration file")
	check := flag.Bool("check", false, "validate the configuration")
	explain := flag.String("explain", "", "TENANT[:PATH] to explain")
	replay := flag.String("replay", "", "access log to replay (- for stdin)")
	quiet := flag.Bool("q", false, "replay: summary only")
	strict := flag.Bool("strict", false, "reject unknown tenants (401)")
	flag.Parse()

	src, err := os.ReadFile(*cfg)
	if err != nil {
		fatal(err)
	}
	e, err := gateway.Load(string(src), gateway.Options{RejectUnknown: *strict})
	if err != nil {
		fatal(fmt.Errorf("%s: %w", *cfg, err))
	}
	switch {
	case *check:
		fmt.Printf("ok: %d tenants: %s\n", len(e.Tenants()), strings.Join(e.Tenants(), ", "))
	case *explain != "":
		tenant, path, _ := strings.Cut(*explain, ":")
		fmt.Print(e.Explain(tenant, path))
	case *replay != "":
		var r io.Reader = os.Stdin
		if *replay != "-" {
			f, err := os.Open(*replay)
			if err != nil {
				fatal(err)
			}
			defer f.Close()
			r = f
		}
		if err := replayLog(e, r, os.Stdout, *quiet); err != nil {
			fatal(err)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gatepol:", err)
	os.Exit(1)
}

// ParseLine parses one access-log line.
func parseLine(line string) (gateway.Request, error) {
	f := strings.Fields(line)
	if len(f) < 4 || len(f) > 5 {
		return gateway.Request{}, fmt.Errorf("want: time tenant method path [addr]")
	}
	at, err := time.Parse(time.RFC3339, f[0])
	if err != nil {
		return gateway.Request{}, err
	}
	r := gateway.Request{At: at, Tenant: f[1], Method: f[2], Path: f[3]}
	if len(f) == 5 {
		if r.Addr, err = netip.ParseAddr(f[4]); err != nil {
			return gateway.Request{}, err
		}
	}
	return r, nil
}

func replayLog(e *gateway.Engine, r io.Reader, w io.Writer, quiet bool) error {
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		req, err := parseLine(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		d := e.Decide(req)
		if !d.Allow && !quiet {
			fmt.Fprintf(w, "%s %s %s %s -> %d %s\n", req.At.Format(time.RFC3339), d.Tenant, req.Method, req.Path, d.Status, d.Reason)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return e.Audit().Summary(w)
}
