package main

import (
	"bili-hardcore-gui/internal/update"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"
)

func main() {
	dir := flag.String("dir", "dist", "directory with all five release assets")
	version := flag.String("version", "", "release tag vX.Y.Z")
	flag.Parse()
	names, err := update.AssetNames(*version)
	if err != nil {
		log.Fatal(err)
	}
	m := update.Manifest{Version: *version, Files: map[string]update.Asset{}}
	for _, name := range names {
		asset, err := checksum(filepath.Join(*dir, name))
		if err != nil {
			log.Fatal(name, ": ", err)
		}
		m.Files[name] = asset
	}
	data, err := update.Sign(m, os.Getenv("MYGO_UPDATE_PRIVATE_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*dir, "update.json"), data, 0644); err != nil {
		log.Fatal(err)
	}
}

func checksum(path string) (update.Asset, error) {
	f, err := os.Open(path)
	if err != nil {
		return update.Asset{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return update.Asset{}, err
	}
	if n <= 0 || n > 2<<30 {
		return update.Asset{}, errors.New("安装包大小异常")
	}
	return update.Asset{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
