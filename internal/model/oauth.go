package model

import "time"

type OceanEngineOAuthCredential struct {
	ID                    string    `json:"id"`
	Provider              string    `json:"provider"`
	AppID                 string    `json:"appId"`
	Secret                string    `json:"secret,omitempty"`
	RedirectURI           string    `json:"redirectUri"`
	AuthorizationBaseURL  string    `json:"authorizationBaseUrl"`
	Scope                 string    `json:"scope,omitempty"`
	MaterialAuth          string    `json:"materialAuth,omitempty"`
	ToolRange             string    `json:"toolRange,omitempty"`
	UpstreamID            string    `json:"upstreamId,omitempty"`
	AccessToken           string    `json:"accessToken,omitempty"`
	RefreshToken          string    `json:"refreshToken,omitempty"`
	AccessTokenExpiresAt  time.Time `json:"accessTokenExpiresAt,omitempty"`
	RefreshTokenExpiresAt time.Time `json:"refreshTokenExpiresAt,omitempty"`
	AdvertiserIDs         []int64   `json:"advertiserIds,omitempty"`
	UserInfoJSON          string    `json:"userInfoJson,omitempty"`
	AuthorizedInfoJSON    string    `json:"authorizedInfoJson,omitempty"`
	LastRefreshAt         time.Time `json:"lastRefreshAt,omitempty"`
	LastRefreshError      string    `json:"lastRefreshError,omitempty"`
	Enabled               bool      `json:"enabled"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}
