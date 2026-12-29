package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultGraphBase     = "https://graph.microsoft.com/v1.0"
	defaultGoogleAPIBase = "https://www.googleapis.com/drive/v3"
)

func (e *Engine) apiClient() *http.Client {
	if e.httpClient != nil {
		return e.httpClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (e *Engine) graphAPI() string {
	if strings.TrimSpace(e.graphBase) != "" {
		return strings.TrimRight(e.graphBase, "/")
	}
	return defaultGraphBase
}

func (e *Engine) googleAPI() string {
	if strings.TrimSpace(e.googleAPIBase) != "" {
		return strings.TrimRight(e.googleAPIBase, "/")
	}
	return defaultGoogleAPIBase
}

func extractAccessToken(tokenJSON string) string {
	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal([]byte(tokenJSON), &parsed) != nil {
		return ""
	}
	return strings.TrimSpace(parsed.AccessToken)
}

func (e *Engine) getJSONWithBearer(ctx context.Context, endpoint, accessToken string, dst any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := e.apiClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, nil
	}
	if dst == nil {
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(dst); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

type graphDriveInfo struct {
	ID        string `json:"id"`
	DriveType string `json:"driveType"`
}

// probeOneDrive resolves profile metadata and picks the first OneDrive drive whose
// root endpoint actually responds HTTP 200 OK (avoiding broken b!... handles).
func (e *Engine) probeOneDrive(ctx context.Context, accessToken string) (driveID, driveType, email, name string) {
	if accessToken == "" {
		return "", "", "", ""
	}
	base := e.graphAPI()

	var me struct {
		DisplayName       string `json:"displayName"`
		Mail              string `json:"mail"`
		UserPrincipalName string `json:"userPrincipalName"`
	}
	if code, err := e.getJSONWithBearer(ctx, base+"/me?$select=displayName,mail,userPrincipalName", accessToken, &me); err == nil && code == http.StatusOK {
		name = strings.TrimSpace(me.DisplayName)
		email = strings.TrimSpace(me.Mail)
		if email == "" {
			email = strings.TrimSpace(me.UserPrincipalName)
		}
	}

	var rootItem struct {
		ID              string `json:"id"`
		ParentReference struct {
			DriveID   string `json:"driveId"`
			DriveType string `json:"driveType"`
		} `json:"parentReference"`
	}
	var rootConfirmed graphDriveInfo
	if code, err := e.getJSONWithBearer(ctx, base+"/me/drive/root?$select=id,parentReference", accessToken, &rootItem); err == nil && code == http.StatusOK && strings.TrimSpace(rootItem.ParentReference.DriveID) != "" {
		rootConfirmed = graphDriveInfo{
			ID:        strings.TrimSpace(rootItem.ParentReference.DriveID),
			DriveType: strings.TrimSpace(rootItem.ParentReference.DriveType),
		}
		if rootConfirmed.DriveType == "" {
			rootConfirmed.DriveType = "personal"
		}
	}

	var primary graphDriveInfo
	if code, err := e.getJSONWithBearer(ctx, base+"/me/drive?$select=id,driveType", accessToken, &primary); err != nil || code != http.StatusOK {
		primary = graphDriveInfo{}
	}

	var list struct {
		Value []graphDriveInfo `json:"value"`
	}
	if code, err := e.getJSONWithBearer(ctx, base+"/me/drives?$select=id,driveType", accessToken, &list); err != nil || code != http.StatusOK {
		list.Value = nil
	}

	candidates := orderOneDriveCandidates(rootConfirmed, primary, list.Value)
	for _, cand := range candidates {
		rootURL := base + "/drives/" + url.PathEscape(cand.ID) + "/root?$select=id"
		code, err := e.getJSONWithBearer(ctx, rootURL, accessToken, nil)
		if err == nil && code == http.StatusOK {
			dt := cand.DriveType
			if dt == "" {
				dt = "personal"
			}
			return cand.ID, dt, email, name
		}
	}
	return "", "", email, name
}

func orderOneDriveCandidates(rootConfirmed, primary graphDriveInfo, list []graphDriveInfo) []graphDriveInfo {
	seen := make(map[string]bool)
	var all []graphDriveInfo
	add := func(d graphDriveInfo) {
		id := strings.TrimSpace(d.ID)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		d.ID = id
		d.DriveType = strings.ToLower(strings.TrimSpace(d.DriveType))
		all = append(all, d)
	}

	// 0. driveId explicitly confirmed by /me/drive/root
	add(rootConfirmed)
	// 1. personal without "b!" prefix
	for _, d := range list {
		if strings.EqualFold(d.DriveType, "personal") && !strings.HasPrefix(strings.TrimSpace(d.ID), "b!") {
			add(d)
		}
	}
	if strings.EqualFold(primary.DriveType, "personal") && !strings.HasPrefix(strings.TrimSpace(primary.ID), "b!") {
		add(primary)
	}
	// 2. any personal
	for _, d := range list {
		if strings.EqualFold(d.DriveType, "personal") {
			add(d)
		}
	}
	if strings.EqualFold(primary.DriveType, "personal") {
		add(primary)
	}
	// 3. primary from /me/drive
	add(primary)
	// 4. business
	for _, d := range list {
		if strings.EqualFold(d.DriveType, "business") {
			add(d)
		}
	}
	// 5. remaining
	for _, d := range list {
		add(d)
	}
	return all
}

// probeGoogleProfile fetches email, display name, and storage quota directly from
// Google Drive v3 API as a fallback when rclone userinfo/about return empty.
func (e *Engine) probeGoogleProfile(ctx context.Context, accessToken string) (email, name string, quota Quota) {
	if accessToken == "" {
		return "", "", Quota{}
	}
	endpoint := e.googleAPI() + "/about?fields=user(emailAddress,displayName),storageQuota(limit,usage)"
	var about struct {
		User struct {
			EmailAddress string `json:"emailAddress"`
			DisplayName  string `json:"displayName"`
		} `json:"user"`
		StorageQuota struct {
			Limit json.Number `json:"limit"`
			Usage json.Number `json:"usage"`
		} `json:"storageQuota"`
	}
	code, err := e.getJSONWithBearer(ctx, endpoint, accessToken, &about)
	if err != nil || code != http.StatusOK {
		return "", "", Quota{}
	}
	email = strings.TrimSpace(about.User.EmailAddress)
	name = strings.TrimSpace(about.User.DisplayName)

	limitStr := strings.TrimSpace(string(about.StorageQuota.Limit))
	usageStr := strings.TrimSpace(string(about.StorageQuota.Usage))
	if limitStr != "" && usageStr != "" {
		limit, lErr := strconv.ParseInt(limitStr, 10, 64)
		usage, uErr := strconv.ParseInt(usageStr, 10, 64)
		if lErr == nil && uErr == nil && limit > 0 && usage >= 0 {
			free := limit - usage
			if free < 0 {
				free = 0
			}
			quota = Quota{Total: limit, Used: usage, Free: free, Known: true}
		}
	}
	return email, name, quota
}
