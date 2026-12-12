// Package harvest (shorthand: harv) implements External API Ingestion, bounded
// Web Crawling, and provenance-sealed artifact atomization into EpiSysDB.
package harvest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"atom-periodic-engine/pkg/lineage"
	"atom-periodic-engine/pkg/wal"
)

const SpeciesExternalCrawlAtom = 0xAF20

type CrawlConfig struct {
	SeedURLs     []string `json:"seed_urls"`
	MaxPages     int      `json:"max_pages"`
	SameHostOnly bool     `json:"same_host_only"`
	BotAgent     string   `json:"bot_agent"`
	AuthHeader   string   `json:"auth_header"`
}

type CrawledRecord struct {
	URL           string `json:"url"`
	StatusCode    int    `json:"status_code"`
	ContentType   string `json:"content_type"`
	BytesRead     int    `json:"bytes_read"`
	AtomizedCount int    `json:"atomized_count"`
	SHA256        string `json:"sha256"`
}

type CrawlReport struct {
	PagesCrawled int             `json:"pages_crawled"`
	TotalAtoms   int             `json:"total_atoms"`
	HeadSeq      uint64          `json:"head_seq"`
	HeadCRC32C   string          `json:"head_crc32c"`
	Records      []CrawledRecord `json:"records"`
}

var hrefRegex = regexp.MustCompile(`href=["']([^"'#]+)["']`)

func CrawlAndSeal(eng *wal.AtomEngine, chain *lineage.SingleLineageChain, cfg CrawlConfig) (CrawlReport, error) {
	if len(cfg.SeedURLs) == 0 {
		return CrawlReport{}, fmt.Errorf("at least one seed_url is required")
	}
	maxPages := cfg.MaxPages
	if maxPages <= 0 || maxPages > 50 {
		maxPages = 10
	}
	agent := cfg.BotAgent
	if agent == "" {
		agent = "EpiSysDB-EpistemicHarvester/58.0"
	}

	seedParsed, err := url.Parse(cfg.SeedURLs[0])
	if err != nil {
		return CrawlReport{}, fmt.Errorf("invalid seed url: %w", err)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	queue := append([]string{}, cfg.SeedURLs...)
	visited := make(map[string]bool)
	var records []CrawledRecord
	totalAtoms := 0

	for len(queue) > 0 && len(records) < maxPages {
		rawURL := queue[0]
		queue = queue[1:]

		if visited[rawURL] {
			continue
		}
		visited[rawURL] = true

		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		if cfg.SameHostOnly && u.Host != seedParsed.Host {
			continue
		}

		req, err := http.NewRequest("GET", rawURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", agent)
		if cfg.AuthHeader != "" {
			req.Header.Set("Authorization", cfg.AuthHeader)
		}
		req.Header.Set("Accept", "application/json, text/html, text/plain;q=0.9")

		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		if readErr != nil || len(body) == 0 {
			continue
		}

		sum := sha256.Sum256(body)
		framed := append([]byte(rawURL+"|"), body...)
		atoms, linErr := chain.AtomizeAndCommit(eng, SpeciesExternalCrawlAtom, framed)
		if linErr != nil {
			continue
		}

		totalAtoms += len(atoms)
		records = append(records, CrawledRecord{
			URL:           rawURL,
			StatusCode:    resp.StatusCode,
			ContentType:   resp.Header.Get("Content-Type"),
			BytesRead:     len(body),
			AtomizedCount: len(atoms),
			SHA256:        hex.EncodeToString(sum[:]),
		})

		if strings.Contains(resp.Header.Get("Content-Type"), "text/html") && len(records) < maxPages {
			matches := hrefRegex.FindAllSubmatch(body, 25)
			for _, m := range matches {
				rel, err := url.Parse(string(m[1]))
				if err != nil {
					continue
				}
				resolved := u.ResolveReference(rel).String()
				if !visited[resolved] {
					queue = append(queue, resolved)
				}
			}
		}
	}

	seq, crc := chain.Head()
	return CrawlReport{
		PagesCrawled: len(records),
		TotalAtoms:   totalAtoms,
		HeadSeq:      seq,
		HeadCRC32C:   fmt.Sprintf("0x%08X", crc),
		Records:      records,
	}, nil
}
