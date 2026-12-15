package links

import (
	"context"
	"slices"
	"sync"
	"time"
)

// MemoryStore is a thread-safe in-memory LinkStore backed by a sync.RWMutex.
type MemoryStore struct {
	mu         sync.RWMutex
	nextID     int64
	campaigns  map[int64]LinkCampaign
	links      map[int64]Link
	pixels     map[int64]LinkPixel
	linkPixels map[int64][]int64
	clicks     []LinkClick
}

// NewMemoryStore initializes an empty thread-safe MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		campaigns:  make(map[int64]LinkCampaign),
		links:      make(map[int64]Link),
		pixels:     make(map[int64]LinkPixel),
		linkPixels: make(map[int64][]int64),
	}
}

func (s *MemoryStore) allocID() int64 {
	s.nextID++
	return s.nextID
}

// CreateCampaign persists a new LinkCampaign in memory.
func (s *MemoryStore) CreateCampaign(_ context.Context, campaign *LinkCampaign) error {
	if err := prepareNewCampaign(campaign); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.campaigns {
		if existing.DeletedAt == nil && existing.Slug == campaign.Slug {
			return ErrDuplicateSlug
		}
	}
	campaign.ID = s.allocID()
	s.campaigns[campaign.ID] = *campaign
	return nil
}

// FindCampaignByID retrieves an active campaign by ID and optional tenant scope.
func (s *MemoryStore) FindCampaignByID(_ context.Context, id int64, tenantID *string) (*LinkCampaign, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	c, ok := s.campaigns[id]
	if !ok || c.DeletedAt != nil || !tenantMatches(c.TenantID, tenantID) {
		return nil, ErrCampaignNotFound
	}
	cp := c
	return &cp, nil
}

// FindCampaignBySlug retrieves an active campaign by slug and optional tenant scope.
func (s *MemoryStore) FindCampaignBySlug(_ context.Context, slug string, tenantID *string) (*LinkCampaign, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, c := range s.campaigns {
		if c.DeletedAt == nil && c.Slug == slug && tenantMatches(c.TenantID, tenantID) {
			cp := c
			return &cp, nil
		}
	}
	return nil, ErrCampaignNotFound
}

// CreatePixel persists a new LinkPixel in memory.
func (s *MemoryStore) CreatePixel(_ context.Context, pixel *LinkPixel) error {
	if err := prepareNewPixel(pixel); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	pixel.ID = s.allocID()
	s.pixels[pixel.ID] = *pixel
	return nil
}

// FindPixelByID retrieves a non-deleted pixel by ID and optional tenant scope.
func (s *MemoryStore) FindPixelByID(_ context.Context, id int64, tenantID *string) (*LinkPixel, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p, ok := s.pixels[id]
	if !ok || p.DeletedAt != nil || !tenantMatches(p.TenantID, tenantID) {
		return nil, ErrPixelNotFound
	}
	cp := p
	return &cp, nil
}

// UpdatePixel updates an existing LinkPixel.
func (s *MemoryStore) UpdatePixel(_ context.Context, pixel *LinkPixel) error {
	if pixel == nil || !pixel.Provider.IsValid() {
		return ErrInvalidPixelProvider
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.pixels[pixel.ID]
	if !ok || existing.DeletedAt != nil {
		return ErrPixelNotFound
	}
	pixel.UpdatedAt = time.Now().UTC()
	if pixel.CreatedAt.IsZero() {
		pixel.CreatedAt = existing.CreatedAt
	}
	if pixel.UUID == "" {
		pixel.UUID = existing.UUID
	}
	s.pixels[pixel.ID] = *pixel
	return nil
}

// DeletePixel soft-deletes a LinkPixel.
func (s *MemoryStore) DeletePixel(_ context.Context, id int64, tenantID *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.pixels[id]
	if !ok || p.DeletedAt != nil || !tenantMatches(p.TenantID, tenantID) {
		return ErrPixelNotFound
	}
	now := time.Now().UTC()
	p.DeletedAt = &now
	s.pixels[id] = p
	return nil
}

// CreateLink persists a Link and attaches pixelIDs.
func (s *MemoryStore) CreateLink(_ context.Context, link *Link, pixelIDs []int64) error {
	if err := prepareNewLink(link); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.links {
		if existing.DeletedAt == nil && existing.Slug == link.Slug {
			return ErrDuplicateSlug
		}
	}
	link.ID = s.allocID()
	s.links[link.ID] = cloneLink(*link)
	if len(pixelIDs) > 0 {
		s.linkPixels[link.ID] = slices.Clone(pixelIDs)
	}
	link.Pixels = s.activePixelsLocked(link.ID)
	return nil
}

// UpdateLink updates a Link and optionally replaces attached pixelIDs when pixelIDs != nil.
func (s *MemoryStore) UpdateLink(_ context.Context, link *Link, pixelIDs *[]int64) error {
	if link == nil || !IsValidSlug(link.Slug) {
		return ErrInvalidSlug
	}
	if !link.Status.IsValid() {
		return ErrInvalidStatus
	}
	if !link.RedirectType.IsValid() {
		return ErrInvalidRedirectType
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.links[link.ID]
	if !ok || existing.DeletedAt != nil {
		return ErrLinkNotFound
	}
	for id, other := range s.links {
		if id != link.ID && other.DeletedAt == nil && other.Slug == link.Slug {
			return ErrDuplicateSlug
		}
	}
	link.UpdatedAt = time.Now().UTC()
	if link.UUID == "" {
		link.UUID = existing.UUID
	}
	if link.CreatedAt.IsZero() {
		link.CreatedAt = existing.CreatedAt
	}
	s.links[link.ID] = cloneLink(*link)
	if pixelIDs != nil {
		s.linkPixels[link.ID] = slices.Clone(*pixelIDs)
	}
	link.Pixels = s.activePixelsLocked(link.ID)
	return nil
}

// DeleteLink soft-deletes a Link by setting DeletedAt.
func (s *MemoryStore) DeleteLink(_ context.Context, id int64, tenantID *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.links[id]
	if !ok || l.DeletedAt != nil || !tenantMatches(l.TenantID, tenantID) {
		return ErrLinkNotFound
	}
	now := time.Now().UTC()
	l.DeletedAt = &now
	s.links[id] = l
	return nil
}

// FindLinkByID retrieves a non-deleted Link with its active pixels.
func (s *MemoryStore) FindLinkByID(_ context.Context, id int64, tenantID *string) (*Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	l, ok := s.links[id]
	if !ok || l.DeletedAt != nil || !tenantMatches(l.TenantID, tenantID) {
		return nil, ErrLinkNotFound
	}
	cp := cloneLink(l)
	cp.Pixels = s.activePixelsLocked(l.ID)
	return &cp, nil
}

// FindLinkBySlug retrieves a non-deleted Link by slug with its active pixels.
func (s *MemoryStore) FindLinkBySlug(_ context.Context, slug string, tenantID *string) (*Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, l := range s.links {
		if l.DeletedAt == nil && l.Slug == slug && tenantMatches(l.TenantID, tenantID) {
			cp := cloneLink(l)
			cp.Pixels = s.activePixelsLocked(l.ID)
			return &cp, nil
		}
	}
	return nil, ErrLinkNotFound
}

// ListLinks returns non-deleted links matching filter ordered by ID ascending.
func (s *MemoryStore) ListLinks(_ context.Context, filter LinkFilter) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []Link
	for _, l := range s.links {
		if l.DeletedAt != nil || !tenantMatches(l.TenantID, filter.TenantID) {
			continue
		}
		if !stringPtrEquals(l.OwnerType, filter.OwnerType) || !stringPtrEquals(l.OwnerID, filter.OwnerID) {
			continue
		}
		if filter.Status != nil && l.Status != *filter.Status {
			continue
		}
		if filter.CampaignID != nil && (l.CampaignID == nil || *l.CampaignID != *filter.CampaignID) {
			continue
		}
		cp := cloneLink(l)
		cp.Pixels = s.activePixelsLocked(l.ID)
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b Link) int { return int(a.ID - b.ID) })
	return out, nil
}

// RecordClick stores a LinkClick and atomically increments the target link's ClicksCount.
func (s *MemoryStore) RecordClick(_ context.Context, click *LinkClick) error {
	if click == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.links[click.LinkID]
	if !ok || l.DeletedAt != nil {
		return ErrLinkNotFound
	}
	if click.CreatedAt.IsZero() {
		click.CreatedAt = time.Now().UTC()
	}
	if click.DeviceType == "" {
		click.DeviceType = DeviceOther
	}
	click.ID = s.allocID()
	s.clicks = append(s.clicks, *click)
	l.ClicksCount++
	s.links[click.LinkID] = l
	return nil
}

func (s *MemoryStore) activePixelsLocked(linkID int64) []LinkPixel {
	ids := s.linkPixels[linkID]
	if len(ids) == 0 {
		return nil
	}
	out := make([]LinkPixel, 0, len(ids))
	for _, pid := range ids {
		p, ok := s.pixels[pid]
		if ok && p.DeletedAt == nil && p.IsActive {
			out = append(out, p)
		}
	}
	return out
}

func cloneLink(l Link) Link {
	cp := l
	cp.TenantID = cloneStringPtr(l.TenantID)
	cp.OwnerType = cloneStringPtr(l.OwnerType)
	cp.OwnerID = cloneStringPtr(l.OwnerID)
	cp.CampaignID = cloneInt64Ptr(l.CampaignID)
	cp.Title = cloneStringPtr(l.Title)
	cp.ExpiresAt = cloneTimePtr(l.ExpiresAt)
	cp.MaxClicks = cloneInt64Ptr(l.MaxClicks)
	cp.PasswordHash = cloneStringPtr(l.PasswordHash)
	cp.CreatedBy = cloneInt64Ptr(l.CreatedBy)
	cp.DeletedAt = cloneTimePtr(l.DeletedAt)
	cp.QROptions = cloneAnyMap(l.QROptions)
	if l.UTMParams != nil {
		cp.UTMParams = make(map[string]*string, len(l.UTMParams))
		for k, v := range l.UTMParams {
			cp.UTMParams[k] = cloneStringPtr(v)
		}
	}
	cp.Pixels = slices.Clone(l.Pixels)
	return cp
}
