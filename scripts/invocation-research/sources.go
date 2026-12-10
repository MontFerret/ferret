package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type upstream struct {
	Repository string   `json:"repository"`
	Revision   string   `json:"revision"`
	Paths      []string `json:"paths"`
}

func (c *campaign) sources() error {
	data, err := os.ReadFile(filepath.Join(c.root, bundle, "upstreams.json"))
	if err != nil {
		return err
	}
	var sources []upstream
	if err := json.Unmarshal(data, &sources); err != nil {
		return err
	}
	client := http.Client{Timeout: 45 * time.Second}
	var inspected []map[string]string
	for _, source := range sources {
		for _, path := range source.Paths {
			url := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", source.Repository, source.Revision, path)
			cache := filepath.Join(c.work, "sources", source.Repository, source.Revision, path)
			data, err := os.ReadFile(cache)
			if os.IsNotExist(err) {
				resp, e := client.Get(url)
				if e != nil {
					return e
				}
				data, err = io.ReadAll(io.LimitReader(resp.Body, 16<<20))
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					return fmt.Errorf("source %s: %s", url, resp.Status)
				}
				if err == nil {
					err = writeHashed(cache, data)
				}
			}
			if err != nil {
				return err
			}
			inspected = append(inspected, map[string]string{"url": url, "sha256": digest(data)})
		}
	}
	data, err = json.MarshalIndent(inspected, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.out, "upstream-files.json"), append(data, '\n'), 0644)
}
