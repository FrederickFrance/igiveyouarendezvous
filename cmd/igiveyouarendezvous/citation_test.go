package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

// zenodo is what this test reads of .zenodo.json, the description Zenodo
// gives each release it archives.
type zenodo struct {
	Title       string `json:"title"`
	UploadType  string `json:"upload_type"`
	Description string `json:"description"`
	Version     string `json:"version"`
	License     string `json:"license"`
	AccessRight string `json:"access_right"`
	Creators    []struct {
		Name        string `json:"name"`
		ORCID       string `json:"orcid"`
		Affiliation string `json:"affiliation"`
	} `json:"creators"`
	Contributors []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"contributors"`
	Keywords []string `json:"keywords"`
}

// citation is what this test reads of CITATION.cff, behind the "Cite this
// repository" of GitHub.
type citation struct {
	Type     string   `yaml:"type"`
	Title    string   `yaml:"title"`
	Abstract string   `yaml:"abstract"`
	Version  string   `yaml:"version"`
	License  []string `yaml:"license"`
	Authors  []struct {
		FamilyNames string `yaml:"family-names"`
		GivenNames  string `yaml:"given-names"`
		ORCID       string `yaml:"orcid"`
		Affiliation string `yaml:"affiliation"`
	} `yaml:"authors"`
	DOI        string   `yaml:"doi"`
	Repository string   `yaml:"repository-code"`
	Keywords   []string `yaml:"keywords"`
}

// The two descriptions of the software for citing it say the same, summary
// and keywords alike: Zenodo
// reads only .zenodo.json when both are there, so the one GitHub shows would
// drift away from it unseen. Same title and author, with the same ORCID; no
// affiliation, the project being a personal one; no version, which the tag
// of each release gives; the licences of the README, the one Zenodo takes
// first. Those who sent a few changes are contributors on Zenodo, not
// authors cited. The DOI of all the versions, which Zenodo gave the first
// one archived, is in CITATION.cff and in the badge of every README.
func TestTheCitationFilesAgree(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", ".zenodo.json"))
	require.NoError(t, err)

	var z zenodo

	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&z), "only the fields this test checks, so that none goes unchecked")

	data, err = os.ReadFile(filepath.Join("..", "..", "CITATION.cff"))
	require.NoError(t, err)

	var c citation
	require.NoError(t, yaml.Unmarshal(data, &c))

	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	require.NoError(t, err)

	module, _, _ := strings.Cut(strings.TrimPrefix(string(mod), "module "), "\n")

	require.Equal(t, "igiveyouarendezvous", z.Title)
	require.Equal(t, z.Title, c.Title)
	require.Equal(t, "software", z.UploadType)
	require.Equal(t, "software", c.Type)
	require.Equal(t, "https://"+module, c.Repository)

	require.Len(t, z.Creators, 1)
	require.Len(t, c.Authors, 1)
	require.Equal(t, c.Authors[0].FamilyNames+", "+c.Authors[0].GivenNames, z.Creators[0].Name)
	require.NotEmpty(t, z.Creators[0].ORCID)
	require.Equal(t, "https://orcid.org/"+z.Creators[0].ORCID, c.Authors[0].ORCID)
	require.Empty(t, z.Creators[0].Affiliation, "a personal project: no affiliation")
	require.Empty(t, c.Authors[0].Affiliation, "a personal project: no affiliation")

	require.Empty(t, z.Version, "the tag of the release gives the version")
	require.Empty(t, c.Version, "the tag of the release gives the version")

	require.Equal(t, []string{"0BSD", "WTFPL"}, c.License)
	require.Equal(t, strings.ToLower(c.License[0]), z.License, "Zenodo writes its licences in lower case")
	require.Contains(t, z.Description, "WTFPL", "Zenodo takes one licence: the description gives the other")
	require.Equal(t, "open", z.AccessRight)
	require.Contains(t, readmes(t)["README.md"], "(0BSD or WTFPL)")

	for _, name := range []string{"LICENSE", "WTFPL.txt"} {
		_, err := os.Stat(filepath.Join("..", "..", name))
		require.NoError(t, err, name)
	}

	require.Equal(t, c.Keywords, z.Keywords)
	require.NotEmpty(t, c.Abstract)
	require.True(t, strings.HasPrefix(z.Description, "<p>"+c.Abstract+"</p>"), "the same summary: %q", c.Abstract)

	require.NotEmpty(t, z.Contributors)

	for _, who := range z.Contributors {
		require.NotEmpty(t, who.Name)
		require.Equal(t, "Other", who.Type, who.Name)
		require.NotEqual(t, z.Creators[0].Name, who.Name, "an author is not a contributor too")
	}

	require.Regexp(t, `^10\.5281/zenodo\.[0-9]+$`, c.DOI, "the DOI of all the versions")

	for name, text := range readmes(t) {
		require.Contains(t, text, "[![DOI](https://zenodo.org/badge/DOI/"+c.DOI+".svg)](https://doi.org/"+c.DOI+")", name)
	}
}
