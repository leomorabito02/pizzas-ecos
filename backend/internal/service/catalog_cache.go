package service

import (
	"sync"
	"time"

	"pizzas-ecos/internal/domain"
)

// CatalogCache provides thread-safe short-TTL in-memory caching for read-mostly catalog data
// (products, vendors, and event configuration), invalidated immediately on admin mutations.
type CatalogCache struct {
	mu  sync.RWMutex
	ttl time.Duration

	products    []domain.Producto
	productsExp time.Time

	vendors    []domain.Vendedor
	vendorsExp time.Time

	config    domain.EventConfig
	configExp time.Time
}

// NewCatalogCache constructs a CatalogCache with the given TTL (defaults to 20s).
func NewCatalogCache(ttl time.Duration) *CatalogCache {
	if ttl <= 0 {
		ttl = 20 * time.Second
	}
	return &CatalogCache{ttl: ttl}
}

func (c *CatalogCache) GetProducts() ([]domain.Producto, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if time.Now().After(c.productsExp) || c.products == nil {
		return nil, false
	}
	out := make([]domain.Producto, len(c.products))
	copy(out, c.products)
	return out, true
}

func (c *CatalogCache) SetProducts(list []domain.Producto) {
	if c == nil {
		return
	}
	cp := make([]domain.Producto, len(list))
	copy(cp, list)
	c.mu.Lock()
	c.products = cp
	c.productsExp = time.Now().Add(c.ttl)
	c.mu.Unlock()
}

func (c *CatalogCache) InvalidateProducts() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.products = nil
	c.productsExp = time.Time{}
	c.mu.Unlock()
}

func (c *CatalogCache) GetVendors() ([]domain.Vendedor, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if time.Now().After(c.vendorsExp) || c.vendors == nil {
		return nil, false
	}
	out := make([]domain.Vendedor, len(c.vendors))
	copy(out, c.vendors)
	return out, true
}

func (c *CatalogCache) SetVendors(list []domain.Vendedor) {
	if c == nil {
		return
	}
	cp := make([]domain.Vendedor, len(list))
	copy(cp, list)
	c.mu.Lock()
	c.vendors = cp
	c.vendorsExp = time.Now().Add(c.ttl)
	c.mu.Unlock()
}

func (c *CatalogCache) InvalidateVendors() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.vendors = nil
	c.vendorsExp = time.Time{}
	c.mu.Unlock()
}

func (c *CatalogCache) GetConfig() (domain.EventConfig, bool) {
	if c == nil {
		return domain.EventConfig{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if time.Now().After(c.configExp) {
		return domain.EventConfig{}, false
	}
	return c.config, true
}

func (c *CatalogCache) SetConfig(cfg domain.EventConfig) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.config = cfg
	c.configExp = time.Now().Add(c.ttl)
	c.mu.Unlock()
}

func (c *CatalogCache) InvalidateConfig() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.config = domain.EventConfig{}
	c.configExp = time.Time{}
	c.mu.Unlock()
}

func (c *CatalogCache) InvalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.products = nil
	c.productsExp = time.Time{}
	c.vendors = nil
	c.vendorsExp = time.Time{}
	c.config = domain.EventConfig{}
	c.configExp = time.Time{}
	c.mu.Unlock()
}
