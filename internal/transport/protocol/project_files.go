package protocol

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

const MaxProjectBytes = 32 * 1024 * 1024
const MaxProjectFileBytes = 8 * 1024 * 1024
const MaxProjectBundleBytes = 48 * 1024 * 1024

type ProjectFile struct {
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	ContentBase64 string `json:"contentBase64"`
}
type ProjectFilesBundle struct {
	BundleID string        `json:"bundleId"`
	SHA256   string        `json:"sha256"`
	Files    []ProjectFile `json:"files"`
}

var fileDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var bundleID = regexp.MustCompile(`^[a-f0-9-]{36}$`)
var projectPath = regexp.MustCompile(`^[A-Za-z0-9_.@()+ -]+(?:/[A-Za-z0-9_.@()+ -]+)*$`)
var reservedProjectPart = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)`)

func ValidProjectFilePath(path string) bool {
	if len(path) > 200 || !projectPath.MatchString(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		lower := strings.ToLower(part)
		if part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || lower == ".git" || lower == "node_modules" || lower == ".venv" || reservedProjectPart.MatchString(part) {
			return false
		}
	}
	return true
}
func ValidFilesDescriptor(value ServiceGitProject) bool {
	return value.Kind == "files" && bundleID.MatchString(value.BundleID) && fileDigest.MatchString(value.SHA256) && value.FileCount >= 0 && value.FileCount <= 512 && value.TotalBytes >= 0 && value.TotalBytes <= MaxProjectBytes && value.Subdirectory == "." && value.RepositoryURL == "" && value.Reference == "" && value.Commit == ""
}
func DecodeProjectFiles(data []byte, expected ServiceGitProject) (*ProjectFilesBundle, error) {
	fail := func() (*ProjectFilesBundle, error) { return nil, errors.New("invalid uploaded project bundle") }
	if len(data) > MaxProjectBundleBytes || !ValidFilesDescriptor(expected) || RejectDuplicateJSONKeys(data) != nil {
		return fail()
	}
	var value ProjectFilesBundle
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil {
		return fail()
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return fail()
	}
	return ValidateProjectFilesBundle(&value, expected)
}
func ValidateProjectFilesBundle(value *ProjectFilesBundle, expected ServiceGitProject) (*ProjectFilesBundle, error) {
	fail := func() (*ProjectFilesBundle, error) { return nil, errors.New("invalid uploaded project bundle") }
	if value == nil || !ValidFilesDescriptor(expected) {
		return fail()
	}
	if value.BundleID != expected.BundleID || value.SHA256 != expected.SHA256 || len(value.Files) != expected.FileCount {
		return fail()
	}
	sort.Slice(value.Files, func(i, j int) bool { return value.Files[i].Path < value.Files[j].Path })
	digest := sha256.New()
	paths := map[string]bool{}
	var total int64
	for _, file := range value.Files {
		key := strings.ToLower(file.Path)
		if !ValidProjectFilePath(file.Path) || paths[key] || file.Size < 0 || file.Size > MaxProjectFileBytes || !fileDigest.MatchString(file.SHA256) || len(file.ContentBase64) > 12*1024*1024 {
			return fail()
		}
		for path := range paths {
			if strings.HasPrefix(path, key+"/") || strings.HasPrefix(key, path+"/") {
				return fail()
			}
		}
		paths[key] = true
		content, err := base64.StdEncoding.Strict().DecodeString(file.ContentBase64)
		if err != nil || int64(len(content)) != file.Size {
			return fail()
		}
		sum := sha256.Sum256(content)
		if hex.EncodeToString(sum[:]) != file.SHA256 {
			return fail()
		}
		total += file.Size
		if total > MaxProjectBytes {
			return fail()
		}
		fmt.Fprintf(digest, "%s\x00%d\x00%s\n", file.Path, file.Size, file.SHA256)
	}
	if total != expected.TotalBytes || hex.EncodeToString(digest.Sum(nil)) != expected.SHA256 {
		return fail()
	}
	return value, nil
}
