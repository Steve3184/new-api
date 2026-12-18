package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/asndb"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const (
	ip2locationASNFileCode = "DBASNLITEMMDB"
	ip2locationASNFileName = "IP2LOCATION-LITE-ASN.MMDB"
	// The ASN LITE archive is about 11MB; the limits only stop a broken or
	// hostile response from filling the disk.
	ip2locationMaxArchiveBytes  = 256 << 20
	ip2locationMaxDatabaseBytes = 512 << 20
	// ip2locationRetryInterval spaces out attempts after a failure, so a bad
	// token or a download limit does not cause a request every check.
	ip2locationRetryInterval = 6 * time.Hour
	ip2locationCheckInterval = 10 * time.Minute
)

var (
	ip2locationDownloadURL = "https://www.ip2location.com/download/"
	ip2locationHTTPClient  = &http.Client{Timeout: 3 * time.Minute}
	// ip2locationDir holds the managed database, relative to the working
	// directory (the /data volume in the Docker image).
	ip2locationDir = "ip2location"
)

var errIP2LocationNotConfigured = common.NewMessage("Enter an IP2Location download token first")
var errIP2LocationBusy = common.NewMessage("An IP2Location update is already running")

// IP2LocationStatus is shown on the settings page.
type IP2LocationStatus struct {
	Configured  bool   `json:"configured"`
	Path        string `json:"path"`
	FileTime    int64  `json:"file_time"`
	LastAttempt int64  `json:"last_attempt"`
	LastSuccess int64  `json:"last_success"`
	LastError   string `json:"last_error"`
	Updating    bool   `json:"updating"`
}

var ip2locationState struct {
	sync.Mutex
	lastAttempt time.Time
	lastSuccess time.Time
	lastError   string
	updating    bool
}

// ManagedASNDatabasePath is where the downloaded IP2Location database lives.
func ManagedASNDatabasePath() string {
	path := filepath.Join(ip2locationDir, ip2locationASNFileName)
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}
	return path
}

// EffectiveASNDatabasePath returns the configured ASN database path, or the
// managed IP2Location copy when only a download token is set.
func EffectiveASNDatabasePath(setting operation_setting.RegistrationRiskSetting) string {
	if path := strings.TrimSpace(setting.ASNDatabasePath); path != "" {
		return path
	}
	if strings.TrimSpace(setting.IP2LocationDownloadSecret) != "" {
		return ManagedASNDatabasePath()
	}
	return ""
}

// UpdateIP2LocationASN downloads the IP2Location ASN LITE database with the
// configured token and replaces the managed copy once it validates.
func UpdateIP2LocationASN(ctx context.Context) error {
	token := strings.TrimSpace(operation_setting.GetRegistrationRiskSetting().IP2LocationDownloadSecret)
	if token == "" {
		return errIP2LocationNotConfigured
	}
	ip2locationState.Lock()
	if ip2locationState.updating {
		ip2locationState.Unlock()
		return errIP2LocationBusy
	}
	ip2locationState.updating = true
	ip2locationState.lastAttempt = time.Now()
	ip2locationState.Unlock()

	err := downloadIP2LocationASN(ctx, token, ManagedASNDatabasePath())

	ip2locationState.Lock()
	ip2locationState.updating = false
	if err != nil {
		ip2locationState.lastError = err.Error()
	} else {
		ip2locationState.lastError = ""
		ip2locationState.lastSuccess = time.Now()
	}
	ip2locationState.Unlock()
	if err != nil {
		return err
	}
	asndb.Default.Reload()
	return nil
}

func downloadIP2LocationASN(ctx context.Context, token, destination string) error {
	directory := filepath.Dir(destination)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	query := url.Values{"token": {token}, "file": {ip2locationASNFileCode}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ip2locationDownloadURL+"?"+query.Encode(), nil)
	if err != nil {
		return errors.New("cannot build the IP2Location download request")
	}
	resp, err := ip2locationHTTPClient.Do(req)
	if err != nil {
		// url.Error repeats the request URL, which carries the token.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("IP2Location download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("IP2Location download returned HTTP %d", resp.StatusCode)
	}

	archive, err := os.CreateTemp(directory, "asn-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	size, err := io.Copy(archive, io.LimitReader(resp.Body, ip2locationMaxArchiveBytes+1))
	if err != nil {
		return fmt.Errorf("IP2Location download failed: %w", err)
	}
	if size > ip2locationMaxArchiveBytes {
		return errors.New("the IP2Location download is larger than expected")
	}
	// IP2Location answers an invalid token or an exceeded download limit
	// with a short plain-text message instead of the archive.
	head := make([]byte, 160)
	n, _ := archive.ReadAt(head, 0)
	if n < 4 || !bytes.Equal(head[:4], []byte("PK\x03\x04")) {
		message := strings.TrimSpace(string(bytes.ToValidUTF8(head[:n], nil)))
		if message == "" {
			message = "empty response"
		}
		return fmt.Errorf("IP2Location refused the download: %s", strings.ReplaceAll(message, token, "***"))
	}

	reader, err := zip.NewReader(archive, size)
	if err != nil {
		return fmt.Errorf("the IP2Location archive is invalid: %w", err)
	}
	var database *zip.File
	for _, file := range reader.File {
		if strings.EqualFold(filepath.Base(file.Name), ip2locationASNFileName) {
			database = file
			break
		}
	}
	if database == nil {
		return errors.New("the IP2Location archive does not contain " + ip2locationASNFileName)
	}
	staged, err := extractIP2LocationDatabase(database, directory)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	if _, err := asndb.Validate(staged); err != nil {
		return fmt.Errorf("the downloaded ASN database is invalid: %w", err)
	}
	return os.Rename(staged, destination)
}

// extractIP2LocationDatabase copies the database out of the archive into a
// temporary file next to its destination, so the final rename is atomic.
func extractIP2LocationDatabase(file *zip.File, directory string) (string, error) {
	source, err := file.Open()
	if err != nil {
		return "", fmt.Errorf("the IP2Location archive is invalid: %w", err)
	}
	defer source.Close()
	staged, err := os.CreateTemp(directory, "asn-*.mmdb")
	if err != nil {
		return "", err
	}
	size, copyErr := io.Copy(staged, io.LimitReader(source, ip2locationMaxDatabaseBytes+1))
	closeErr := staged.Close()
	switch {
	case copyErr != nil:
		err = fmt.Errorf("the IP2Location archive is invalid: %w", copyErr)
	case closeErr != nil:
		err = closeErr
	case size > ip2locationMaxDatabaseBytes:
		err = errors.New("the ASN database in the IP2Location archive is larger than expected")
	}
	if err != nil {
		_ = os.Remove(staged.Name())
		return "", err
	}
	return staged.Name(), nil
}

// GetIP2LocationStatus reports the managed database and the last update.
func GetIP2LocationStatus(setting operation_setting.RegistrationRiskSetting) IP2LocationStatus {
	status := IP2LocationStatus{
		Configured: strings.TrimSpace(setting.IP2LocationDownloadSecret) != "",
		Path:       ManagedASNDatabasePath(),
	}
	if info, err := os.Stat(status.Path); err == nil {
		status.FileTime = info.ModTime().Unix()
	}
	ip2locationState.Lock()
	defer ip2locationState.Unlock()
	status.LastError, status.Updating = ip2locationState.lastError, ip2locationState.updating
	if !ip2locationState.lastAttempt.IsZero() {
		status.LastAttempt = ip2locationState.lastAttempt.Unix()
	}
	if !ip2locationState.lastSuccess.IsZero() {
		status.LastSuccess = ip2locationState.lastSuccess.Unix()
	}
	return status
}

// StartIP2LocationUpdateTask keeps the managed database fresh: it downloads
// when the file is missing or older than the configured number of days, and
// waits ip2locationRetryInterval after a failed attempt.
func StartIP2LocationUpdateTask() {
	go func() {
		for {
			if ip2locationUpdateDue(time.Now()) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				if err := UpdateIP2LocationASN(ctx); err != nil {
					common.SysError("IP2Location ASN update: " + err.Error())
				} else {
					common.SysLog("IP2Location ASN database updated")
				}
				cancel()
			}
			time.Sleep(ip2locationCheckInterval)
		}
	}()
}

func ip2locationUpdateDue(now time.Time) bool {
	setting := operation_setting.GetRegistrationRiskSetting()
	if strings.TrimSpace(setting.IP2LocationDownloadSecret) == "" || strings.TrimSpace(setting.ASNDatabasePath) != "" {
		return false
	}
	ip2locationState.Lock()
	lastAttempt, lastError := ip2locationState.lastAttempt, ip2locationState.lastError
	ip2locationState.Unlock()
	if lastError != "" && now.Sub(lastAttempt) < ip2locationRetryInterval {
		return false
	}
	info, err := os.Stat(ManagedASNDatabasePath())
	if err != nil {
		return true
	}
	return now.Sub(info.ModTime()) >= time.Duration(max(setting.IP2LocationUpdateDays, 1))*24*time.Hour
}
