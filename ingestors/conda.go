package ingestors

import (
	"time"

	"github.com/librariesio/depper/data"
	log "github.com/sirupsen/logrus"
)

// Staggered so the two repos never download their large repodata at the same time.
// Minutes are chosen to avoid the */5 and 2-59/5 schedules of other ingestors.
const (
	condaForgeSchedule = "1,31 * * * *"
	condaMainSchedule  = "16,46 * * * *"
)

const (
	CondaForge CondaRepository = "conda_forge"
	CondaMain  CondaRepository = "conda_main"
)

type CondaRepository string

type CondaIngestor struct {
	LatestRun  time.Time
	Repository CondaRepository
}

func NewConda(repository CondaRepository) *CondaIngestor {
	return &CondaIngestor{
		Repository: repository,
	}
}

func (ingestor *CondaIngestor) Schedule() string {
	if ingestor.Repository == CondaMain {
		return condaMainSchedule
	}
	return condaForgeSchedule
}

func (ingestor *CondaIngestor) Name() string {
	return string(ingestor.Repository)
}

func (ingestor *CondaIngestor) Ingest() []data.PackageVersion {
	// Until we save LatestRun state, we need to set a LatestRun to avoid scanning every single release in the index.
	bookmark, err := getBookmarkTime(ingestor, time.Now().AddDate(-1, 0, 0))
	if err != nil {
		log.WithFields(log.Fields{"ingestor": ingestor.Name(), "error": err}).Fatal()
	}
	parser := ingestor.GetParser()

	results, err := parser.GetPackages(bookmark)
	if err != nil {
		log.WithFields(log.Fields{"ingestor": ingestor.Name(), "error": err}).Error()
		return results
	}
	if len(results) > 0 {
		if _, err := setBookmarkTime(ingestor, data.MaxCreatedAt(results)); err != nil {
			log.WithFields(log.Fields{"ingestor": ingestor.Name()}).Fatal(err)
		}
	}

	return results
}

func (ingestor *CondaIngestor) GetParser() *CondaParser {
	url := map[CondaRepository]string{
		CondaMain:  "https://repo.anaconda.com/pkgs/main",
		CondaForge: "https://conda.anaconda.org/conda-forge",
	}[ingestor.Repository]

	return NewCondaParser(url, ingestor.Name())
}
