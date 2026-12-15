// Package links provides pure-Go headless short links, retargeting pixel
// bridge rendering, privacy-preserving IP hashing, GeoIP/User-Agent detection,
// and portable multi-dialect analytics following the Linkxtr Behavioral Spec.
package links

import "errors"

var (
	// ErrLinkNotFound indicates that no active (non-deleted) short link matches the slug or ID.
	ErrLinkNotFound = errors.New("links: short link not found")
	// ErrLinkExpired indicates that the link is paused, archived, or past expires_at.
	ErrLinkExpired = errors.New("links: short link has expired or is inactive")
	// ErrLinkLimitReached indicates that clicks_count has reached max_clicks.
	ErrLinkLimitReached = errors.New("links: short link has reached its maximum click limit")
	// ErrPasswordRequired indicates that a password-protected link has no authorized session.
	ErrPasswordRequired = errors.New("links: password required to access this destination")
	// ErrInvalidPassword indicates that a submitted password is empty or does not match password_hash.
	ErrInvalidPassword = errors.New("links: invalid password")
	// ErrCustomScriptsDisabled indicates that PixelProviderCustom was invoked without AllowCustomScripts.
	ErrCustomScriptsDisabled = errors.New("links: custom pixel scripts are disabled")

	// ErrInvalidStatus indicates an unsupported LinkStatus value.
	ErrInvalidStatus = errors.New("links: invalid link status")
	// ErrInvalidRedirectType indicates an unsupported HTTP redirect status code.
	ErrInvalidRedirectType = errors.New("links: invalid redirect type")
	// ErrInvalidDeviceType indicates an unsupported DeviceType value.
	ErrInvalidDeviceType = errors.New("links: invalid device type")
	// ErrInvalidPixelProvider indicates an unsupported PixelProvider value.
	ErrInvalidPixelProvider = errors.New("links: invalid pixel provider")
	// ErrInvalidSlug indicates an empty or malformed short link slug.
	ErrInvalidSlug = errors.New("links: invalid slug")
	// ErrInvalidDestinationURL indicates an empty or malformed destination URL.
	ErrInvalidDestinationURL = errors.New("links: invalid destination url")
	// ErrDuplicateSlug indicates that an active record already uses the same slug.
	ErrDuplicateSlug = errors.New("links: slug already exists")
	// ErrUnsupportedDialect indicates an unknown SQL dialect name.
	ErrUnsupportedDialect = errors.New("links: unsupported sql dialect")
	// ErrCampaignNotFound indicates that no active campaign matches the query.
	ErrCampaignNotFound = errors.New("links: campaign not found")
	// ErrPixelNotFound indicates that no active pixel matches the query.
	ErrPixelNotFound = errors.New("links: pixel not found")
)
