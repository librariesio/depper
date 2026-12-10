package ingestors

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/librariesio/depper/data"
)

var architectures = []string{"linux-32", "linux-64", "linux-aarch64", "linux-armv6l", "linux-armv7l", "linux-ppc64le", "osx-64", "win-64", "win-32", "noarch", "zos-z"}

// The repodata "packages" key we stream through.
const condaPackagesKey = "packages"

type CondaParser struct {
	URL      string
	Platform string
}

// The subset of a repodata package entry that we care about.
type condaPackageEntry struct {
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	Timestamp json.RawMessage `json:"timestamp"`
}

func NewCondaParser(url string, platform string) *CondaParser {
	return &CondaParser{
		URL:      url,
		Platform: platform,
	}
}

func (parser *CondaParser) GetPackages(lastRun time.Time) ([]data.PackageVersion, error) {
	var results []data.PackageVersion
	for _, arch := range architectures {
		var err error
		results, err = parser.getArchPackages(arch, lastRun, results)
		if err != nil {
			return results, err
		}
	}
	return results, nil
}

// getArchPackages streams a single architecture's repodata.json so that the
// (potentially hundreds of MB) file is never held in memory in full.
func (parser *CondaParser) getArchPackages(arch string, lastRun time.Time, results []data.PackageVersion) ([]data.PackageVersion, error) {
	response, err := depperGetUrl(fmt.Sprintf("%s/%s/repodata.json", parser.URL, arch))
	if err != nil {
		return results, err
	}
	defer response.Body.Close()

	decoder := json.NewDecoder(response.Body)
	if err := expectDelim(decoder, '{'); err != nil {
		return results, err
	}

	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return results, err
		}
		if key, _ := keyToken.(string); key != condaPackagesKey {
			if err := skipValue(decoder); err != nil {
				return results, err
			}
			continue
		}
		// Everything we need lives under "packages", so stop reading once it's done.
		return parser.readPackages(decoder, lastRun, results)
	}

	return results, fmt.Errorf("%s/repodata.json: key path not found: %s", arch, condaPackagesKey)
}

func (parser *CondaParser) readPackages(decoder *json.Decoder, lastRun time.Time, results []data.PackageVersion) ([]data.PackageVersion, error) {
	if err := expectDelim(decoder, '{'); err != nil {
		return results, err
	}
	for decoder.More() {
		// The key is the package filename, which we don't need.
		if _, err := decoder.Token(); err != nil {
			return results, err
		}
		var entry condaPackageEntry
		if err := decoder.Decode(&entry); err != nil {
			return results, err
		}

		timestamp, _ := strconv.ParseInt(string(entry.Timestamp), 10, 64)
		timeCode := time.Unix(0, timestamp*int64(time.Millisecond))
		if timeCode.Before(lastRun) {
			continue
		}

		results = append(results,
			data.PackageVersion{
				Platform:     parser.Platform,
				Name:         entry.Name,
				Version:      entry.Version,
				CreatedAt:    timeCode,
				DiscoveryLag: time.Since(timeCode),
			})
	}
	return results, expectDelim(decoder, '}')
}

func expectDelim(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); !ok || delim != want {
		return fmt.Errorf("unexpected JSON token %v, expected %v", token, want)
	}
	return nil
}

// skipValue consumes the next JSON value token by token. Decoding into a
// throwaway value would buffer the entire value, which defeats streaming for
// large sibling keys such as "packages.conda".
func skipValue(decoder *json.Decoder) error {
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			if delim == '{' || delim == '[' {
				depth++
			} else {
				depth--
			}
		}
		if depth == 0 {
			return nil
		}
	}
}
