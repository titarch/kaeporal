package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/titarch/kaeporal/internal/files"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/sig"
)

const usage = `usage:
  kaeporal serve   [-dir DIR] [-addr ADDR]     serve DIR read-only (active.json, slot files)
  kaeporal publish [-games DIR] [-public DIR]  publish the newest game in DIR; needs ROOM_URL, ROOM_PASSWORD, ZNX_VERSION
  kaeporal keygen  [-key FILE]                 make the host's signing key, print its public key
  kaeporal sign    [-key FILE] FILE            write FILE.sig`

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal(usage)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "publish":
		err = publish(os.Args[2:])
	case "keygen":
		err = keygen(os.Args[2:])
	case "sign":
		err = signFile(os.Args[2:])
	default:
		err = errors.New(usage)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	dir := fl.String("dir", "/srv", "folder to serve")
	addr := fl.String("addr", ":38282", "listen address")
	fl.Parse(args)
	s := &http.Server{
		Addr:              *addr,
		Handler:           files.Handler(os.DirFS(*dir)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
	}
	log.Printf("serving %s on %s", *dir, *addr)
	return s.ListenAndServe()
}

func publish(args []string) error {
	fl := flag.NewFlagSet("publish", flag.ExitOnError)
	games := fl.String("games", "/room/games", "folder of generated games (.zip)")
	public := fl.String("public", "/room/public", "folder that serve shares")
	fl.Parse(args)
	o := room.Options{Room: os.Getenv("ROOM_URL"), Password: os.Getenv("ROOM_PASSWORD"), Zootr: os.Getenv("ZNX_VERSION"), Now: time.Now()}
	if o.Room == "" || o.Password == "" || o.Zootr == "" {
		return errors.New("publish: ROOM_URL, ROOM_PASSWORD and ZNX_VERSION must be set")
	}
	game, err := newest(*games)
	if err != nil {
		return err
	}
	a, err := room.Publish(game, *public, o)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(a.Slots))
	for n := range a.Slots {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("published %s for %v\n", a.Game, names)
	return nil
}

func newest(dir string) (string, error) {
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	if err != nil || len(zips) == 0 {
		return "", fmt.Errorf("no game in %s: run 'just room-generate' first", dir)
	}
	best, bestT := "", time.Time{}
	for _, z := range zips {
		if st, err := os.Stat(z); err == nil && st.ModTime().After(bestT) {
			best, bestT = z, st.ModTime()
		}
	}
	return best, nil
}

func defaultKey() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "signing.key"
	}
	return filepath.Join(dir, "kaeporal", "signing.key")
}

func keygen(args []string) error {
	fl := flag.NewFlagSet("keygen", flag.ExitOnError)
	key := fl.String("key", defaultKey(), "private key file to create")
	fl.Parse(args)
	if err := os.MkdirAll(filepath.Dir(*key), 0o700); err != nil {
		return err
	}
	pub, err := sig.GenerateKey(*key)
	if err != nil {
		return err
	}
	fmt.Printf("private key: %s (keep it off git, back it up)\npublic key:  %s\n", *key, pub)
	return nil
}

func signFile(args []string) error {
	fl := flag.NewFlagSet("sign", flag.ExitOnError)
	key := fl.String("key", defaultKey(), "private key file")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("sign: one file to sign")
	}
	data, err := os.ReadFile(fl.Arg(0))
	if err != nil {
		return err
	}
	s, err := sig.Sign(*key, data)
	if err != nil {
		return err
	}
	return os.WriteFile(fl.Arg(0)+".sig", []byte(s+"\n"), 0o644)
}
